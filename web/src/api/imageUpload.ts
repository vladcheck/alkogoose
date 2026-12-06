import type { ApiClient } from "@/api/client";
import { createUpload, deleteUpload, putUploadBlob } from "@/api/endpoints";
import type { MediaConfirm } from "@/api/types";

const imageTypes = ["image/jpeg", "image/png", "image/webp", "image/gif", "image/avif"];
export const IMAGE_UPLOAD_ACCEPT = imageTypes.join(",");

export async function uploadImage(client: ApiClient, file: File): Promise<MediaConfirm> {
  if (!imageTypes.includes(file.type)) {
    throw new Error("Выберите изображение в формате JPEG, PNG, WebP, GIF или AVIF");
  }
  if (file.size === 0 || file.size > 5 * 1024 * 1024) {
    throw new Error("Выберите изображение размером до 5 МБ");
  }
  const { upload_id } = await createUpload(client, {
    filename: file.name,
    content_type: file.type,
    size_bytes: file.size,
  });
  try {
    await putUploadBlob(client, upload_id, file, file.type);
    return await client.request<MediaConfirm>(
      "POST",
      `/uploads/${encodeURIComponent(upload_id)}/confirm`,
    );
  } catch (error) {
    await deleteUpload(client, upload_id).catch(() => undefined);
    throw error;
  }
}
