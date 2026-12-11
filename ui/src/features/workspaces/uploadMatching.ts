import type { UploadFile, UploadSession } from '../../api';

export function findResumableUpload(sessions: UploadSession[], files: UploadFile[]) {
  return sessions.find((session) =>
    (session.state === 'uploading' || session.state === 'processing') &&
    session.files.length === files.length &&
    files.every((file, i) =>
      file.size === session.files[i].size && file.sha256 === session.files[i].sha256));
}
