package app.maltese.hyperllm.gateway.billing;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import java.io.BufferedReader;
import java.io.BufferedWriter;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.channels.FileChannel;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Predicate;

/**
 * Durable local disk Write-Ahead Log used only as a fallback when publishing
 * billing settlement events to Kafka fails.
 *
 * <p>Each record is stored as {@code <key>\t<json>\n} and fsynced on append.
 * On replay, the active file is rotated to a draining sibling file so new
 * fallback writes never block or interleave with replay.
 */
public class BillingEventWal implements AutoCloseable {

    private static final Logger log = LoggerFactory.getLogger(BillingEventWal.class);

    public record Entry(String key, String payload) {
    }

    private final Path activePath;
    private final Path drainingPath;
    private final Object lock = new Object();
    private final AtomicInteger pendingCount = new AtomicInteger(0);
    private FileChannel channel;

    public BillingEventWal(Path activePath) {
        this.activePath = activePath;
        this.drainingPath = activePath.resolveSibling(activePath.getFileName() + ".draining");
        this.pendingCount.set(countExistingLines(activePath) + countExistingLines(drainingPath));
    }

    public int pendingCount() {
        return pendingCount.get();
    }

    public void append(String key, String payload) {
        if (key == null || payload == null) {
            throw new IllegalArgumentException("WAL key and payload must not be null");
        }
        String sanitizedPayload = payload.replace('\n', ' ').replace('\r', ' ');
        byte[] line = (key + "\t" + sanitizedPayload + "\n").getBytes(StandardCharsets.UTF_8);
        synchronized (lock) {
            try {
                FileChannel ch = ensureChannel();
                ByteBuffer buf = ByteBuffer.wrap(line);
                while (buf.hasRemaining()) {
                    ch.write(buf);
                }
                ch.force(true);
                pendingCount.incrementAndGet();
            } catch (IOException e) {
                log.error("Failed to append billing event to local WAL {}: {}", activePath, e.getMessage(), e);
            }
        }
    }

    /**
     * Replays pending WAL entries in order using {@code sender}. Stops at the first
     * entry where {@code sender} returns false and preserves all remaining entries
     * durably on disk.
     *
     * @return number of entries successfully replayed
     */
    public int replay(Predicate<Entry> sender) {
        if (pendingCount.get() == 0 && !Files.exists(activePath) && !Files.exists(drainingPath)) {
            return 0;
        }
        synchronized (lock) {
            try {
                if (!Files.exists(drainingPath) && Files.exists(activePath) && Files.size(activePath) > 0) {
                    closeChannelLocked();
                    Files.move(activePath, drainingPath);
                }
            } catch (IOException e) {
                log.error("Failed to rotate billing WAL for replay: {}", e.getMessage(), e);
                return 0;
            }
        }

        if (!Files.exists(drainingPath)) {
            return 0;
        }

        List<Entry> entries = readEntries(drainingPath);
        int sent = 0;
        for (Entry entry : entries) {
            if (!sender.test(entry)) {
                break;
            }
            sent++;
        }

        if (sent == entries.size()) {
            try {
                Files.deleteIfExists(drainingPath);
            } catch (IOException e) {
                log.warn("Could not delete drained WAL file {}: {}", drainingPath, e.getMessage());
            }
        } else if (sent > 0) {
            rewriteEntries(drainingPath, entries.subList(sent, entries.size()));
        }

        if (sent > 0) {
            pendingCount.addAndGet(-sent);
        }
        return sent;
    }

    @Override
    public void close() {
        synchronized (lock) {
            closeChannelLocked();
        }
    }

    private FileChannel ensureChannel() throws IOException {
        if (channel != null && channel.isOpen()) {
            return channel;
        }
        Path parent = activePath.getParent();
        if (parent != null) {
            Files.createDirectories(parent);
        }
        channel = FileChannel.open(
                activePath,
                StandardOpenOption.CREATE,
                StandardOpenOption.WRITE,
                StandardOpenOption.APPEND);
        return channel;
    }

    private void closeChannelLocked() {
        if (channel != null) {
            try {
                channel.close();
            } catch (IOException ignored) {
            }
            channel = null;
        }
    }

    private static List<Entry> readEntries(Path path) {
        List<Entry> entries = new ArrayList<>();
        try (BufferedReader reader = Files.newBufferedReader(path, StandardCharsets.UTF_8)) {
            String line;
            while ((line = reader.readLine()) != null) {
                int tab = line.indexOf('\t');
                if (tab <= 0 || tab >= line.length() - 1) {
                    continue;
                }
                entries.add(new Entry(line.substring(0, tab), line.substring(tab + 1)));
            }
        } catch (IOException e) {
            log.error("Failed to read billing WAL {}: {}", path, e.getMessage(), e);
        }
        return entries;
    }

    private static void rewriteEntries(Path path, List<Entry> remaining) {
        Path tmp = path.resolveSibling(path.getFileName() + ".tmp");
        try (BufferedWriter writer = Files.newBufferedWriter(
                tmp,
                StandardCharsets.UTF_8,
                StandardOpenOption.CREATE,
                StandardOpenOption.TRUNCATE_EXISTING,
                StandardOpenOption.WRITE)) {
            for (Entry entry : remaining) {
                writer.write(entry.key());
                writer.write('\t');
                writer.write(entry.payload());
                writer.newLine();
            }
            writer.flush();
            Files.move(tmp, path, java.nio.file.StandardCopyOption.REPLACE_EXISTING);
        } catch (IOException e) {
            log.error("Failed to rewrite remaining WAL entries to {}: {}", path, e.getMessage(), e);
        }
    }

    private static int countExistingLines(Path path) {
        if (!Files.exists(path)) {
            return 0;
        }
        int count = 0;
        try (BufferedReader reader = Files.newBufferedReader(path, StandardCharsets.UTF_8)) {
            while (reader.readLine() != null) {
                count++;
            }
        } catch (IOException ignored) {
        }
        return count;
    }
}
