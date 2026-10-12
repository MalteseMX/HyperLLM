package app.maltese.hyperllm.protocol.ir;

/**
 * A media source used by image and file content blocks.
 */
public sealed interface IrMediaSource
        permits IrMediaSource.Base64, IrMediaSource.Url, IrMediaSource.FileId {

    record Base64(String mediaType, String data) implements IrMediaSource {

        public Base64 {
            if (mediaType == null || mediaType.isBlank()) {
                throw new IllegalArgumentException("mediaType must not be blank");
            }
            if (data == null) {
                throw new IllegalArgumentException("data must not be null");
            }
        }
    }

    record Url(String mediaType, String url) implements IrMediaSource {

        public Url {
            if (url == null || url.isBlank()) {
                throw new IllegalArgumentException("url must not be blank");
            }
        }
    }

    record FileId(String fileId) implements IrMediaSource {

        public FileId {
            if (fileId == null || fileId.isBlank()) {
                throw new IllegalArgumentException("fileId must not be blank");
            }
        }
    }
}
