package app.maltese.hyperllm.console.auth;

import app.maltese.hyperllm.console.error.ApiException;
import app.maltese.hyperllm.console.error.ErrorCode;
import app.maltese.hyperllm.console.security.UserPrincipal;
import app.maltese.hyperllm.common.auth.PasswordHasher;
import app.maltese.hyperllm.common.auth.RecoveryCodes;
import app.maltese.hyperllm.common.auth.Tokens;
import app.maltese.hyperllm.common.auth.Totp;
import app.maltese.hyperllm.common.crypto.CredentialCipher;
import app.maltese.hyperllm.common.crypto.EncryptedSecret;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Service;

import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.List;
import java.util.UUID;

@Service
public class UserAuthService {

    private final UserAuthRepository repository;
    private final UserAuthProperties properties;
    private final PasswordHasher passwordHasher = new PasswordHasher();
    private final String credentialKey;
    private final String credentialKeyVersion;

    public UserAuthService(
            UserAuthRepository repository,
            UserAuthProperties properties,
            @Value("${hyperllm.credentials.key:}") String credentialKey,
            @Value("${hyperllm.credentials.key-version:v1}") String credentialKeyVersion
    ) {
        this.repository = repository;
        this.properties = properties;
        this.credentialKey = credentialKey;
        this.credentialKeyVersion = credentialKeyVersion;
    }

    public AuthDtos.TokenResponse login(AuthDtos.LoginRequest request) {
        String email = request.email().trim().toLowerCase(java.util.Locale.ROOT);
        UserAuthRepository.AuthAccount account = repository.findByEmail(email)
                .orElseThrow(() -> unauthorized("invalid email or password"));

        if (!"active".equals(account.status())) {
            throw unauthorized("user account is not active");
        }
        if (account.lockedUntil() != null && account.lockedUntil().isAfter(Instant.now())) {
            throw unauthorized("account is temporarily locked");
        }
        if (account.passwordHash() == null
                || !passwordHasher.verify(request.password(), account.passwordHash())) {
            repository.incrementFailures(
                    account.id(),
                    properties.getMaxFailedAttempts(),
                    properties.getLockDuration().toSeconds());
            throw unauthorized("invalid email or password");
        }

        if (account.totpEnabled()) {
            boolean hasTotp = request.totpCode() != null && !request.totpCode().isBlank();
            boolean hasRecovery = request.recoveryCode() != null && !request.recoveryCode().isBlank();
            if (!hasTotp && !hasRecovery) {
                throw new ApiException(ErrorCode.SECOND_FACTOR_REQUIRED, "second factor required");
            }
            if (!verifySecondFactor(account, request)) {
                repository.incrementFailures(
                        account.id(),
                        properties.getMaxFailedAttempts(),
                        properties.getLockDuration().toSeconds());
                throw unauthorized("invalid totp or recovery code");
            }
        }

        repository.clearFailures(account.id());
        return issue(account);
    }

    public AuthDtos.TokenResponse refresh(AuthDtos.RefreshRequest request) {
        UserAuthRepository.AuthSession session = repository
                .findByRefreshHash(Tokens.hash(request.refreshToken()))
                .orElseThrow(() -> unauthorized("invalid refresh token"));
        if (session.revokedAt() != null
                || session.refreshExpiresAt() == null
                || !session.refreshExpiresAt().isAfter(Instant.now())) {
            throw unauthorized("refresh token expired");
        }
        UserAuthRepository.AuthAccount account = repository.findById(session.accountId())
                .filter(candidate -> "active".equals(candidate.status()))
                .orElseThrow(() -> unauthorized("user account is not active"));

        TokenPair pair = pair();
        repository.rotateSession(
                session.id(),
                Tokens.hash(pair.accessToken()),
                Tokens.hash(pair.refreshToken()),
                pair.accessExpiresAt(),
                pair.refreshExpiresAt());
        return response(pair);
    }

    public void logout(String accessToken) {
        repository.revokeByAccessHash(Tokens.hash(accessToken));
    }

    public UserPrincipal authenticate(String accessToken) {
        UserAuthRepository.AuthSession session = repository
                .findByAccessHash(Tokens.hash(accessToken))
                .orElseThrow(() -> unauthorized("invalid access token"));
        if (session.revokedAt() != null
                || session.accessExpiresAt() == null
                || !session.accessExpiresAt().isAfter(Instant.now())) {
            throw unauthorized("access token expired");
        }
        UserAuthRepository.AuthAccount account = repository.findById(session.accountId())
                .filter(candidate -> "active".equals(candidate.status()))
                .orElseThrow(() -> unauthorized("user account is not active"));
        return new UserPrincipal(account.id(), account.email());
    }

    public AuthDtos.TotpSetupResponse setupTotp(UserPrincipal principal) {
        UserAuthRepository.AuthAccount account = requireAccount(principal.id());
        if (account.totpEnabled()) {
            throw new ApiException(ErrorCode.CONFLICT, "TOTP is already enabled");
        }
        String secret = Totp.generateSecret();
        repository.updateTotp(account.id(), encrypt(secret), false);
        return new AuthDtos.TotpSetupResponse(
                secret,
                Totp.provisioningUri("HyperLLM Console", account.email(), secret));
    }

    public AuthDtos.RecoveryCodesResponse confirmTotp(
            UserPrincipal principal,
            AuthDtos.TotpConfirmRequest request
    ) {
        UserAuthRepository.AuthAccount account = requireAccount(principal.id());
        if (account.totpSecretCiphertext() == null) {
            throw new ApiException(ErrorCode.CONFLICT, "TOTP is not initialized");
        }
        String secret = decrypt(account.totpSecretCiphertext());
        if (!Totp.verify(secret, request.code(), Instant.now())) {
            throw unauthorized("invalid totp code");
        }
        RecoveryCodes.Generated generated = RecoveryCodes.generate();
        repository.updateTotp(account.id(), account.totpSecretCiphertext(), true);
        repository.updateRecoveryCodes(account.id(), generated.hashes());
        return new AuthDtos.RecoveryCodesResponse(generated.plaintext());
    }

    public AuthDtos.RecoveryCodesResponse regenerateRecoveryCodes(UserPrincipal principal) {
        UserAuthRepository.AuthAccount account = requireAccount(principal.id());
        if (!account.totpEnabled()) {
            throw new ApiException(ErrorCode.CONFLICT, "TOTP is not enabled");
        }
        RecoveryCodes.Generated generated = RecoveryCodes.generate();
        repository.updateRecoveryCodes(account.id(), generated.hashes());
        return new AuthDtos.RecoveryCodesResponse(generated.plaintext());
    }

    public boolean totpEnabled(UUID userId) {
        return repository.findById(userId)
                .map(UserAuthRepository.AuthAccount::totpEnabled)
                .orElse(false);
    }

    public void createCredential(UUID adminId, String password) {
        repository.createCredential(adminId, passwordHasher.hash(password));
    }

    private boolean verifySecondFactor(
            UserAuthRepository.AuthAccount account,
            AuthDtos.LoginRequest request
    ) {
        if (request.totpCode() != null && !request.totpCode().isBlank()) {
            if (account.totpSecretCiphertext() == null) {
                return false;
            }
            return Totp.verify(
                    decrypt(account.totpSecretCiphertext()),
                    request.totpCode(),
                    Instant.now());
        }
        if (request.recoveryCode() != null && !request.recoveryCode().isBlank()) {
            String hash = RecoveryCodes.hash(request.recoveryCode().trim());
            List<String> remaining = new ArrayList<>(account.recoveryCodeHashes());
            if (!remaining.remove(hash)) {
                return false;
            }
            repository.updateRecoveryCodes(account.id(), remaining);
            return true;
        }
        return false;
    }

    private UserAuthRepository.AuthAccount requireAccount(UUID id) {
        return repository.findById(id)
                .orElseThrow(() -> unauthorized("admin account not found"));
    }

    private AuthDtos.TokenResponse issue(UserAuthRepository.AuthAccount account) {
        TokenPair pair = pair();
        repository.insertSession(
                account.id(),
                Tokens.hash(pair.accessToken()),
                Tokens.hash(pair.refreshToken()),
                pair.accessExpiresAt(),
                pair.refreshExpiresAt());
        return response(pair);
    }

    private TokenPair pair() {
        Instant now = Instant.now();
        return new TokenPair(
                Tokens.random(),
                Tokens.random(),
                now.plus(properties.getAccessTtl()),
                now.plus(properties.getRefreshTtl()));
    }

    private static AuthDtos.TokenResponse response(TokenPair pair) {
        return new AuthDtos.TokenResponse(
                "Bearer",
                pair.accessToken(),
                pair.accessExpiresAt(),
                pair.refreshToken(),
                pair.refreshExpiresAt());
    }

    private String encrypt(String plaintext) {
        return cipher().encrypt(plaintext).ciphertext();
    }

    private String decrypt(String ciphertext) {
        return cipher().decrypt(new EncryptedSecret(ciphertext, credentialKeyVersion));
    }

    private CredentialCipher cipher() {
        if (credentialKey == null || credentialKey.isBlank()) {
            throw new ApiException(
                    ErrorCode.SERVICE_UNAVAILABLE,
                    "credential encryption is not configured");
        }
        try {
            return new CredentialCipher(
                    Base64.getDecoder().decode(credentialKey), credentialKeyVersion);
        } catch (IllegalArgumentException e) {
            throw new ApiException(
                    ErrorCode.SERVICE_UNAVAILABLE,
                    "credential encryption key is invalid");
        }
    }

    private static ApiException unauthorized(String message) {
        return new ApiException(ErrorCode.UNAUTHENTICATED, message);
    }

    private record TokenPair(
            String accessToken,
            String refreshToken,
            Instant accessExpiresAt,
            Instant refreshExpiresAt
    ) {
    }
}
