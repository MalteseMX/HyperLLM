package app.maltese.hyperllm.common.config;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.Map;

final class DotEnv {

    private DotEnv() {
    }

    static Map<String, Object> load(Path directory) {
        Path current = directory.toAbsolutePath().normalize();
        for (int level = 0; level < 3 && current != null; level++, current = current.getParent()) {
            Path file = current.resolve(".env");
            if (Files.exists(file)) {
                return read(file);
            }
        }
        return Map.of();
    }

    private static Map<String, Object> read(Path file) {
        Map<String, Object> values = new LinkedHashMap<>();
        try {
            var lines = Files.readAllLines(file, StandardCharsets.UTF_8);
            for (int index = 0; index < lines.size(); index++) {
                String line = lines.get(index).trim();
                if (line.isEmpty() || line.startsWith("#")) {
                    continue;
                }
                if (line.startsWith("export ")) {
                    line = line.substring(7).trim();
                }
                int separator = line.indexOf('=');
                if (separator < 0) {
                    throw invalidLine(file, index);
                }
                String key = line.substring(0, separator).trim();
                if (!key.matches("[A-Za-z_][A-Za-z0-9_]*")) {
                    throw invalidLine(file, index);
                }
                values.put(key, parseValue(line.substring(separator + 1).trim(), file, index));
            }
            return values;
        } catch (IOException e) {
            throw new UncheckedIOException("Cannot read " + file, e);
        }
    }

    private static String parseValue(String value, Path file, int index) {
        if (value.isEmpty()) {
            return value;
        }
        char quote = value.charAt(0);
        if (quote != '\'' && quote != '"') {
            for (int i = 0; i < value.length(); i++) {
                if (value.charAt(i) == '#' && (i == 0 || Character.isWhitespace(value.charAt(i - 1)))) {
                    return value.substring(0, i).stripTrailing();
                }
            }
            return value;
        }

        StringBuilder result = new StringBuilder();
        for (int i = 1; i < value.length(); i++) {
            char character = value.charAt(i);
            if (character == quote) {
                String remainder = value.substring(i + 1).trim();
                if (!remainder.isEmpty() && !remainder.startsWith("#")) {
                    throw invalidLine(file, index);
                }
                return result.toString();
            }
            if (quote == '"' && character == '\\' && i + 1 < value.length()) {
                char next = value.charAt(i + 1);
                switch (next) {
                    case 'n' -> result.append('\n');
                    case 'r' -> result.append('\r');
                    case 't' -> result.append('\t');
                    case '\\', '"' -> result.append(next);
                    default -> {
                        result.append(character);
                        continue;
                    }
                }
                i++;
            } else {
                result.append(character);
            }
        }
        throw invalidLine(file, index);
    }

    private static IllegalArgumentException invalidLine(Path file, int index) {
        return new IllegalArgumentException("Invalid .env entry in " + file + " at line " + (index + 1));
    }
}
