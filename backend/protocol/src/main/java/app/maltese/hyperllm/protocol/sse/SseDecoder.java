package app.maltese.hyperllm.protocol.sse;

import app.maltese.hyperllm.protocol.error.ProtocolException;

import java.nio.ByteBuffer;
import java.nio.CharBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.CharsetDecoder;
import java.nio.charset.CoderResult;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

/**
 * Incremental SSE decoder.
 *
 * <p>The decoder owns only transport framing. It does not interpret protocol
 * payloads, including the OpenAI {@code [DONE]} sentinel.</p>
 */
public final class SseDecoder {

    private final CharsetDecoder decoder = StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT);

    private ByteBuffer pendingBytes = ByteBuffer.allocate(0);
    private final StringBuilder line = new StringBuilder();
    private final StringBuilder data = new StringBuilder();
    private String eventName;
    private String lastEventId;
    private Integer retry;
    private boolean lastWasCarriageReturn;
    private boolean finished;

    public List<SseEvent> feed(byte[] bytes) {
        if (bytes == null) {
            throw new IllegalArgumentException("bytes must not be null");
        }
        if (finished) {
            throw new IllegalStateException("decoder already finished");
        }
        return decode(bytes, false);
    }

    public List<SseEvent> finish() {
        if (finished) {
            return List.of();
        }
        finished = true;
        List<SseEvent> events = new ArrayList<>(decode(new byte[0], true));
        if (!line.isEmpty()) {
            SseEvent event = processLine();
            if (event != null) {
                events.add(event);
            }
        }
        SseEvent event = dispatch();
        if (event != null) {
            events.add(event);
        }
        return events;
    }

    private List<SseEvent> decode(byte[] bytes, boolean endOfInput) {
        ByteBuffer input = ByteBuffer.allocate(pendingBytes.remaining() + bytes.length);
        input.put(pendingBytes);
        input.put(bytes);
        input.flip();

        StringBuilder decoded = new StringBuilder();
        CharBuffer chars = CharBuffer.allocate(Math.max(32, input.remaining() + 4));
        while (true) {
            CoderResult result = decoder.decode(input, chars, endOfInput);
            chars.flip();
            decoded.append(chars);
            chars.clear();
            if (result.isUnderflow()) {
                break;
            }
            if (result.isOverflow()) {
                chars = CharBuffer.allocate(chars.capacity() * 2);
                continue;
            }
            try {
                result.throwException();
            } catch (CharacterCodingException e) {
                throw ProtocolException.invalidRequest("invalid UTF-8 in SSE stream", e);
            }
        }

        if (endOfInput) {
            chars = CharBuffer.allocate(8);
            while (decoder.flush(chars).isOverflow()) {
                chars.flip();
                decoded.append(chars);
                chars = CharBuffer.allocate(chars.capacity() * 2);
            }
            chars.flip();
            decoded.append(chars);
        }

        if (input.hasRemaining()) {
            ByteBuffer remainder = ByteBuffer.allocate(input.remaining());
            remainder.put(input);
            remainder.flip();
            pendingBytes = remainder;
        } else {
            pendingBytes = ByteBuffer.allocate(0);
        }

        List<SseEvent> events = new ArrayList<>();
        processCharacters(decoded, events);
        return events;
    }

    private void processCharacters(CharSequence chars, List<SseEvent> events) {
        for (int i = 0; i < chars.length(); i++) {
            char c = chars.charAt(i);
            if (c == '\r') {
                SseEvent event = processLine();
                if (event != null) {
                    events.add(event);
                }
                lastWasCarriageReturn = true;
            } else if (c == '\n') {
                if (!lastWasCarriageReturn) {
                    SseEvent event = processLine();
                    if (event != null) {
                        events.add(event);
                    }
                }
                lastWasCarriageReturn = false;
            } else {
                lastWasCarriageReturn = false;
                line.append(c);
            }
        }
    }

    private SseEvent processLine() {
        String value = line.toString();
        line.setLength(0);
        if (value.isEmpty()) {
            return dispatch();
        }
        if (value.charAt(0) == ':') {
            return null;
        }
        int colon = value.indexOf(':');
        String field;
        String fieldValue;
        if (colon < 0) {
            field = value;
            fieldValue = "";
        } else {
            field = value.substring(0, colon);
            fieldValue = value.substring(colon + 1);
            if (fieldValue.startsWith(" ")) {
                fieldValue = fieldValue.substring(1);
            }
        }
        switch (field) {
            case "event" -> eventName = fieldValue;
            case "data" -> data.append(fieldValue).append('\n');
            case "id" -> lastEventId = fieldValue;
            case "retry" -> parseRetry(fieldValue);
            default -> {
                // SSE extensions are ignored by the framing layer.
            }
        }
        return null;
    }

    private void parseRetry(String value) {
        if (value.isEmpty()) {
            return;
        }
        try {
            int parsed = Integer.parseInt(value);
            if (parsed >= 0) {
                retry = parsed;
            }
        } catch (NumberFormatException ignored) {
            // Invalid retry values are ignored per SSE.
        }
    }

    private SseEvent dispatch() {
        if (data.isEmpty()) {
            eventName = null;
            return null;
        }
        data.setLength(data.length() - 1);
        SseEvent event = new SseEvent(
                eventName == null ? "message" : eventName,
                data.toString(),
                lastEventId,
                retry);
        eventName = null;
        data.setLength(0);
        return event;
    }
}
