package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.account.AdminAccount;
import app.maltese.hyperllm.domain.account.AdminAccountRepository;
import app.maltese.hyperllm.domain.account.AdminAccountStatus;
import app.maltese.hyperllm.domain.account.NewAdminAccount;
import app.maltese.hyperllm.persistence.jooq.tables.records.AdminAccountRecord;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.NoSuchElementException;
import java.util.Optional;
import java.util.UUID;

import static app.maltese.hyperllm.persistence.jooq.Tables.ADMIN_ACCOUNT;

@Repository
public final class JooqAdminAccountRepository implements AdminAccountRepository {

    private final DSLContext dsl;

    public JooqAdminAccountRepository(DSLContext dsl) {
        this.dsl = dsl;
    }

    @Override
    public AdminAccount insert(NewAdminAccount account) {
        AdminAccountRecord record = dsl.insertInto(ADMIN_ACCOUNT)
                .set(ADMIN_ACCOUNT.EMAIL, account.email())
                .set(ADMIN_ACCOUNT.DISPLAY_NAME, account.displayName())
                .set(ADMIN_ACCOUNT.ROLE, account.role())
                .returning()
                .fetchOne();
        if (record == null) {
            throw new IllegalStateException("admin_account insert returned no row");
        }
        return map(record);
    }

    @Override
    public Optional<AdminAccount> findById(UUID id) {
        return dsl.selectFrom(ADMIN_ACCOUNT)
                .where(ADMIN_ACCOUNT.ID.eq(id))
                .fetchOptional(this::map);
    }

    @Override
    public Optional<AdminAccount> findByEmail(String email) {
        return dsl.selectFrom(ADMIN_ACCOUNT)
                .where(ADMIN_ACCOUNT.EMAIL.eq(email))
                .fetchOptional(this::map);
    }

    @Override
    public List<AdminAccount> findAll(int limit, int offset) {
        JooqSupport.requirePage(limit, offset);
        return dsl.selectFrom(ADMIN_ACCOUNT)
                .orderBy(ADMIN_ACCOUNT.CREATED_AT, ADMIN_ACCOUNT.ID)
                .limit(limit)
                .offset(offset)
                .fetch(this::map);
    }

    @Override
    public AdminAccount update(AdminAccount account) {
        AdminAccountRecord record = dsl.update(ADMIN_ACCOUNT)
                .set(ADMIN_ACCOUNT.EMAIL, account.email())
                .set(ADMIN_ACCOUNT.DISPLAY_NAME, account.displayName())
                .set(ADMIN_ACCOUNT.ROLE, account.role())
                .set(ADMIN_ACCOUNT.STATUS, JooqSupport.wire(account.status()))
                .set(ADMIN_ACCOUNT.UPDATED_AT, DSL.currentOffsetDateTime())
                .where(ADMIN_ACCOUNT.ID.eq(account.id()))
                .returning()
                .fetchOne();
        if (record == null) {
            throw new NoSuchElementException("admin account not found: " + account.id());
        }
        return map(record);
    }

    private AdminAccount map(AdminAccountRecord record) {
        return new AdminAccount(
                record.getId(),
                record.getEmail(),
                record.getDisplayName(),
                record.getRole(),
                JooqSupport.wire(AdminAccountStatus.class, record.getStatus()),
                JooqSupport.toInstant(record.getCreatedAt()),
                JooqSupport.toInstant(record.getUpdatedAt()));
    }
}
