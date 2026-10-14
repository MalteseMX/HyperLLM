package app.maltese.hyperllm.persistence;

import app.maltese.hyperllm.domain.shared.JsonObject;
import app.maltese.hyperllm.domain.shared.WireEnum;
import app.maltese.hyperllm.domain.shared.WireEnums;
import org.jooq.JSONB;
import org.jooq.postgres.extensions.types.Inet;
import tools.jackson.core.JacksonException;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.ObjectMapper;

import java.net.InetAddress;
import java.net.UnknownHostException;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.Map;

final class JooqSupport {

    private static final TypeReference<Map<String, Object>> MAP_TYPE = new TypeReference<>() {
    };

    private JooqSupport() {
    }

    static Instant toInstant(OffsetDateTime value) {
        return value == null ? null : value.toInstant();
    }

    static OffsetDateTime toOffsetDateTime(Instant value) {
        return value == null ? null : value.atOffset(ZoneOffset.UTC);
    }

    static <E extends Enum<E> & WireEnum> E wire(Class<E> type, String value) {
        return WireEnums.fromWire(type, value);
    }

    static String wire(WireEnum value) {
        return value.wireValue();
    }

    static JSONB toJson(JsonObject json, ObjectMapper mapper) {
        if (json == null) {
            return null;
        }
        try {
            return JSONB.valueOf(mapper.writeValueAsString(json.values()));
        } catch (JacksonException e) {
            throw new IllegalArgumentException("could not serialize JSON object", e);
        }
    }

    static JsonObject fromJson(JSONB json, ObjectMapper mapper) {
        if (json == null) {
            return null;
        }
        try {
            return JsonObject.of(mapper.readValue(json.data(), MAP_TYPE));
        } catch (JacksonException e) {
            throw new IllegalArgumentException("could not parse JSON object", e);
        }
    }

    static Inet toInet(String ip) {
        if (ip == null) {
            return null;
        }
        try {
            return Inet.valueOf(InetAddress.getByName(ip));
        } catch (UnknownHostException e) {
            throw new IllegalArgumentException("invalid IP address: " + ip, e);
        }
    }

    static String fromInet(Inet inet) {
        return inet == null ? null : inet.address().getHostAddress();
    }

    static void requirePage(int limit, int offset) {
        if (limit < 0 || offset < 0) {
            throw new IllegalArgumentException("limit and offset must not be negative");
        }
    }
}
