package app.maltese.hyperllm.protocol.sse;

import app.maltese.hyperllm.protocol.error.ProtocolException;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/**
 * Incremental byte-level SSE decoder.
 *
 * <p>The decoder owns only transport framing and strict RFC 3629 UTF-8 validation.
 * It does not interpret protocol payloads, including the OpenAI {@code [DONE]} sentinel.</p>
 */
public final class SseDecoder {

    private static final int INITIAL_LINE_CAPACITY = 512;
    private static final int INITIAL_DATA_CAPACITY = 1024;
    private static final int MAX_RETAINED_CAPACITY = 65_536;

    private static final byte[] EV_MESSAGE = bytes("message");
    private static final byte[] EV_CONTENT_BLOCK_DELTA = bytes("content_block_delta");
    private static final byte[] EV_CONTENT_BLOCK_START = bytes("content_block_start");
    private static final byte[] EV_CONTENT_BLOCK_STOP = bytes("content_block_stop");
    private static final byte[] EV_MESSAGE_START = bytes("message_start");
    private static final byte[] EV_MESSAGE_DELTA = bytes("message_delta");
    private static final byte[] EV_MESSAGE_STOP = bytes("message_stop");
    private static final byte[] EV_PING = bytes("ping");
    private static final byte[] EV_ERROR = bytes("error");
    private static final byte[] EV_RESP_TEXT_DELTA = bytes("response.output_text.delta");
    private static final byte[] EV_RESP_ARGS_DELTA = bytes("response.function_call_arguments.delta");
    private static final byte[] EV_RESP_REASONING_DELTA = bytes("response.reasoning_text.delta");
    private static final byte[] EV_RESP_REASONING_SUMMARY_DELTA = bytes("response.reasoning_summary_text.delta");
    private static final byte[] EV_RESP_REFUSAL_DELTA = bytes("response.refusal.delta");

    private byte[] lineBuf = new byte[INITIAL_LINE_CAPACITY];
    private int lineLen;
    private byte[] dataBuf = new byte[INITIAL_DATA_CAPACITY];
    private int dataLen;

    private int utf8Remaining;
    private int utf8MinNext = 0x80;
    private int utf8MaxNext = 0xBF;

    private String eventName;
    private String lastEventId;
    private Integer retry;
    private boolean lastWasCarriageReturn;
    private boolean finished;

    public List<SseEvent> feed(byte[] bytes) {
        if (bytes == null) {
            throw new IllegalArgumentException("bytes must not be null");
        }
        List<SseEvent> events = new ArrayList<>();
        feed(bytes, 0, bytes.length, (event, data, off, len, id, retryVal) ->
                events.add(new SseEvent(
                        event,
                        new String(data, off, len, StandardCharsets.UTF_8),
                        id,
                        retryVal)));
        return events;
    }

    public void feed(byte[] bytes, int offset, int length, SseFrameConsumer sink) {
        if (bytes == null) {
            throw new IllegalArgumentException("bytes must not be null");
        }
        if (sink == null) {
            throw new IllegalArgumentException("sink must not be null");
        }
        if (offset < 0 || length < 0 || offset > bytes.length - length) {
            throw new IndexOutOfBoundsException("invalid slice [" + offset + ", " + length + ")");
        }
        if (finished) {
            throw new IllegalStateException("decoder already finished");
        }

        int i = offset;
        int end = offset + length;
        while (i < end) {
            if (lastWasCarriageReturn) {
                lastWasCarriageReturn = false;
                if (bytes[i] == '\n') {
                    i++;
                    continue;
                }
            }

            int start = i;
            while (i < end) {
                byte b = bytes[i];
                if (b >= 0) {
                    if (utf8Remaining != 0) {
                        throw ProtocolException.invalidRequest("invalid UTF-8 in SSE stream");
                    }
                    if (b == '\r' || b == '\n') {
                        break;
                    }
                    i++;
                } else {
                    validateUtf8NonAscii(b);
                    i++;
                }
            }

            if (i < end) {
                int chunkLen = i - start;
                if (lineLen == 0) {
                    processLine(bytes, start, chunkLen, sink);
                } else {
                    if (chunkLen > 0) {
                        appendLine(bytes, start, chunkLen);
                    }
                    int totalLen = lineLen;
                    lineLen = 0;
                    processLine(lineBuf, 0, totalLen, sink);
                    if (lineBuf.length > MAX_RETAINED_CAPACITY) {
                        lineBuf = new byte[INITIAL_LINE_CAPACITY];
                    }
                }
                lastWasCarriageReturn = (bytes[i] == '\r');
                i++;
            } else if (i > start) {
                appendLine(bytes, start, i - start);
            }
        }
    }

    public List<SseEvent> finish() {
        if (finished) {
            return List.of();
        }
        List<SseEvent> events = new ArrayList<>();
        finish((event, data, off, len, id, retryVal) ->
                events.add(new SseEvent(
                        event,
                        new String(data, off, len, StandardCharsets.UTF_8),
                        id,
                        retryVal)));
        return events;
    }

    public void finish(SseFrameConsumer sink) {
        if (sink == null) {
            throw new IllegalArgumentException("sink must not be null");
        }
        if (finished) {
            return;
        }
        finished = true;
        if (utf8Remaining != 0) {
            throw ProtocolException.invalidRequest("invalid UTF-8 in SSE stream");
        }
        if (lineLen > 0) {
            int totalLen = lineLen;
            lineLen = 0;
            processLine(lineBuf, 0, totalLen, sink);
        }
        dispatch(sink);
    }

    private void validateUtf8NonAscii(byte b) {
        int u = b & 0xFF;
        if (utf8Remaining > 0) {
            if (u < utf8MinNext || u > utf8MaxNext) {
                throw ProtocolException.invalidRequest("invalid UTF-8 in SSE stream");
            }
            utf8Remaining--;
            utf8MinNext = 0x80;
            utf8MaxNext = 0xBF;
            return;
        }
        if (u >= 0xC2 && u <= 0xDF) {
            utf8Remaining = 1;
            utf8MinNext = 0x80;
            utf8MaxNext = 0xBF;
        } else if (u == 0xE0) {
            utf8Remaining = 2;
            utf8MinNext = 0xA0;
            utf8MaxNext = 0xBF;
        } else if ((u >= 0xE1 && u <= 0xEC) || (u >= 0xEE && u <= 0xEF)) {
            utf8Remaining = 2;
            utf8MinNext = 0x80;
            utf8MaxNext = 0xBF;
        } else if (u == 0xED) {
            utf8Remaining = 2;
            utf8MinNext = 0x80;
            utf8MaxNext = 0x9F;
        } else if (u == 0xF0) {
            utf8Remaining = 3;
            utf8MinNext = 0x90;
            utf8MaxNext = 0xBF;
        } else if (u >= 0xF1 && u <= 0xF3) {
            utf8Remaining = 3;
            utf8MinNext = 0x80;
            utf8MaxNext = 0xBF;
        } else if (u == 0xF4) {
            utf8Remaining = 3;
            utf8MinNext = 0x80;
            utf8MaxNext = 0x8F;
        } else {
            throw ProtocolException.invalidRequest("invalid UTF-8 in SSE stream");
        }
    }

    private void processLine(byte[] src, int off, int len, SseFrameConsumer sink) {
        if (len == 0) {
            dispatch(sink);
            return;
        }
        if (src[off] == ':') {
            return;
        }
        int end = off + len;
        int colon = -1;
        for (int p = off; p < end; p++) {
            if (src[p] == ':') {
                colon = p;
                break;
            }
        }
        int fieldLen;
        int valStart;
        int valLen;
        if (colon < 0) {
            fieldLen = len;
            valStart = end;
            valLen = 0;
        } else {
            fieldLen = colon - off;
            valStart = colon + 1;
            if (valStart < end && src[valStart] == ' ') {
                valStart++;
            }
            valLen = end - valStart;
        }

        if (fieldLen == 4
                && src[off] == 'd'
                && src[off + 1] == 'a'
                && src[off + 2] == 't'
                && src[off + 3] == 'a') {
            appendDataLine(src, valStart, valLen);
        } else if (fieldLen == 5
                && src[off] == 'e'
                && src[off + 1] == 'v'
                && src[off + 2] == 'e'
                && src[off + 3] == 'n'
                && src[off + 4] == 't') {
            eventName = decodeEventName(src, valStart, valLen);
        } else if (fieldLen == 2
                && src[off] == 'i'
                && src[off + 1] == 'd') {
            lastEventId = new String(src, valStart, valLen, StandardCharsets.UTF_8);
        } else if (fieldLen == 5
                && src[off] == 'r'
                && src[off + 1] == 'e'
                && src[off + 2] == 't'
                && src[off + 3] == 'r'
                && src[off + 4] == 'y') {
            parseRetry(src, valStart, valLen);
        }
        // Unknown SSE extension fields are ignored by the framing layer.
    }

    private void dispatch(SseFrameConsumer sink) {
        if (dataLen == 0) {
            eventName = null;
            return;
        }
        int payloadLen = dataLen - 1;
        String dispatchedEvent = (eventName == null || eventName.isEmpty()) ? "message" : eventName;
        eventName = null;
        dataLen = 0;
        try {
            sink.onEvent(dispatchedEvent, dataBuf, 0, payloadLen, lastEventId, retry);
        } finally {
            if (dataBuf.length > MAX_RETAINED_CAPACITY) {
                dataBuf = new byte[INITIAL_DATA_CAPACITY];
            }
        }
    }

    private void appendLine(byte[] src, int off, int len) {
        int needed = lineLen + len;
        if (needed > lineBuf.length) {
            lineBuf = Arrays.copyOf(lineBuf, growCapacity(lineBuf.length, needed));
        }
        System.arraycopy(src, off, lineBuf, lineLen, len);
        lineLen = needed;
    }

    private void appendDataLine(byte[] src, int off, int len) {
        int needed = dataLen + len + 1;
        if (needed > dataBuf.length) {
            dataBuf = Arrays.copyOf(dataBuf, growCapacity(dataBuf.length, needed));
        }
        if (len > 0) {
            System.arraycopy(src, off, dataBuf, dataLen, len);
            dataLen += len;
        }
        dataBuf[dataLen++] = '\n';
    }

    private static int growCapacity(int current, int needed) {
        int next = current;
        while (next < needed) {
            next = next < (Integer.MAX_VALUE >> 1) ? next << 1 : needed;
        }
        return next;
    }

    private void parseRetry(byte[] src, int off, int len) {
        if (len == 0) {
            return;
        }
        long parsed = 0;
        for (int i = off; i < off + len; i++) {
            int digit = src[i] - '0';
            if (digit < 0 || digit > 9) {
                return;
            }
            parsed = parsed * 10 + digit;
            if (parsed > Integer.MAX_VALUE) {
                return;
            }
        }
        retry = (int) parsed;
    }

    private static String decodeEventName(byte[] src, int off, int len) {
        if (len == 0) {
            return "";
        }
        return switch (len) {
            case 4 -> matches(src, off, EV_PING) ? "ping" : toUtf8(src, off, len);
            case 5 -> matches(src, off, EV_ERROR) ? "error" : toUtf8(src, off, len);
            case 7 -> matches(src, off, EV_MESSAGE) ? "message" : toUtf8(src, off, len);
            case 12 -> matches(src, off, EV_MESSAGE_STOP) ? "message_stop" : toUtf8(src, off, len);
            case 13 -> {
                if (matches(src, off, EV_MESSAGE_START)) {
                    yield "message_start";
                }
                if (matches(src, off, EV_MESSAGE_DELTA)) {
                    yield "message_delta";
                }
                yield toUtf8(src, off, len);
            }
            case 18 -> matches(src, off, EV_CONTENT_BLOCK_STOP) ? "content_block_stop" : toUtf8(src, off, len);
            case 19 -> {
                if (matches(src, off, EV_CONTENT_BLOCK_DELTA)) {
                    yield "content_block_delta";
                }
                if (matches(src, off, EV_CONTENT_BLOCK_START)) {
                    yield "content_block_start";
                }
                yield toUtf8(src, off, len);
            }
            case 22 -> matches(src, off, EV_RESP_REFUSAL_DELTA) ? "response.refusal.delta" : toUtf8(src, off, len);
            case 26 -> matches(src, off, EV_RESP_TEXT_DELTA) ? "response.output_text.delta" : toUtf8(src, off, len);
            case 29 -> matches(src, off, EV_RESP_REASONING_DELTA) ? "response.reasoning_text.delta" : toUtf8(src, off, len);
            case 37 -> matches(src, off, EV_RESP_REASONING_SUMMARY_DELTA)
                    ? "response.reasoning_summary_text.delta"
                    : toUtf8(src, off, len);
            case 38 -> matches(src, off, EV_RESP_ARGS_DELTA)
                    ? "response.function_call_arguments.delta"
                    : toUtf8(src, off, len);
            default -> toUtf8(src, off, len);
        };
    }

    private static boolean matches(byte[] src, int off, byte[] expected) {
        return Arrays.equals(src, off, off + expected.length, expected, 0, expected.length);
    }

    private static String toUtf8(byte[] src, int off, int len) {
        return new String(src, off, len, StandardCharsets.UTF_8);
    }

    private static byte[] bytes(String ascii) {
        return ascii.getBytes(StandardCharsets.US_ASCII);
    }
}
