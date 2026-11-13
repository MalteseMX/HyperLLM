package app.maltese.hyperllm.gateway.billing;

import app.maltese.hyperllm.domain.billing.PriceScope;
import app.maltese.hyperllm.domain.billing.PriceVersion;
import app.maltese.hyperllm.domain.shared.CurrencyCode;
import app.maltese.hyperllm.domain.shared.Money;
import app.maltese.hyperllm.gateway.config.EstimateProperties;
import org.junit.jupiter.api.Test;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

class BillingEstimatorTest {

    @Test
    void utf8ByteArrayEstimateMatchesStringEstimateForAsciiChineseAndEmoji() {
        BillingEstimator estimator = new BillingEstimator(new EstimateProperties());
        Instant now = Instant.now();
        CurrencyCode usd = CurrencyCode.of("USD");
        PriceVersion price = new PriceVersion(
                UUID.randomUUID(), PriceScope.DOWNSTREAM, UUID.randomUUID(), null, usd,
                Money.of("1", "USD"), Money.of("2", "USD"),
                Money.of("0.1", "USD"), Money.of("0.2", "USD"),
                now, now);

        for (String sample : new String[]{
                "",
                "{\"model\":\"bench\",\"messages\":[{\"role\":\"user\",\"content\":\"hello world\"}]}",
                "{\"content\":\"你好世界，测试中文和🚀🎉表情符号混合UTF-8字节计数\"}"
        }) {
            byte[] utf8 = sample.getBytes(StandardCharsets.UTF_8);
            assertThat(BillingEstimator.utf8CodePointCount(utf8))
                    .isEqualTo(sample.codePointCount(0, sample.length()));
            assertThat(estimator.estimate(utf8, price))
                    .isEqualTo(estimator.estimate(sample, price));
        }
    }

    @Test
    void swarUtf8CodePointCountMatchesScalarAcrossAlignmentsAndLargeBodies() {
        assertThat(BillingEstimator.utf8CodePointCount(null)).isZero();
        assertThat(BillingEstimator.utf8CodePointCount(new byte[0])).isZero();

        String[] atoms = {"a", "é", "中", "🚀"};
        StringBuilder sb = new StringBuilder();
        for (int len = 0; len < 64; len++) {
            sb.append(atoms[len % atoms.length]);
            String s = sb.toString();
            byte[] utf8 = s.getBytes(StandardCharsets.UTF_8);
            assertThat(BillingEstimator.utf8CodePointCount(utf8))
                    .as("len=%d bytes=%d", len + 1, utf8.length)
                    .isEqualTo(s.codePointCount(0, s.length()));
        }

        // 400KB mixed ASCII + CJK + Emoji payload
        String block = "The quick brown fox 你好世界🚀 café 1234567890 ";
        String large = block.repeat(8000);
        byte[] largeUtf8 = large.getBytes(StandardCharsets.UTF_8);
        assertThat(largeUtf8.length).isGreaterThan(350_000);
        assertThat(BillingEstimator.utf8CodePointCount(largeUtf8))
                .isEqualTo(large.codePointCount(0, large.length()));
    }
}
