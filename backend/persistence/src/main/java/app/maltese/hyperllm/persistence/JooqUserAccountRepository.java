package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.account.NewUserAccount;
import app.maltese.hyperllm.domain.account.UserAccount;
import app.maltese.hyperllm.domain.account.UserAccountRepository;
import app.maltese.hyperllm.domain.account.UserAccountStatus;
import app.maltese.hyperllm.persistence.jooq.tables.records.UserAccountRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.USER_ACCOUNT;

@Repository
public final class JooqUserAccountRepository implements UserAccountRepository {

    private final DSLContext dsl;

    public JooqUserAccountRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public UserAccount insert(NewUserAccount account) {
        UserAccountRecord record = dsl.insertInto(USER_ACCOUNT)
                .set(USER_ACCOUNT.EMAIL, account.email())
                .set(USER_ACCOUNT.DISPLAY_NAME, account.displayName())
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("user_account insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<UserAccount> findById(UUID id) {
        return dsl.selectFrom(USER_ACCOUNT)
                .where(USER_ACCOUNT.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<UserAccount> findByEmail(String email) {
        return dsl.selectFrom(USER_ACCOUNT)
                .where(USER_ACCOUNT.EMAIL.eq(email))
                .fetchOptional(this::map);
    }

    @Override
    public List<UserAccount> findAll(int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(USER_ACCOUNT)
                .orderBy(USER_ACCOUNT.CREATED_AT, USER_ACCOUNT.ID)
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public UserAccount update(UserAccount account) {
        UserAccountRecord record = dsl.update(USER_ACCOUNT)
                .set(USER_ACCOUNT.EMAIL, account.email())
                .set(USER_ACCOUNT.DISPLAY_NAME, account.displayName())
                .set(USER_ACCOUNT.STATUS, JooqSupport.wire(account.status()))
                .set(USER_ACCOUNT.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(USER_ACCOUNT.ID.eq(account.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("user account not found: " + account.id());
        }
        return map(record);
    }

    private UserAccount map(UserAccountRecord record) {
        return new UserAccount(
                record.getId(),
                record.getEmail(),
                record.getDisplayName(),
                JooqSupport.wire(UserAccountStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
