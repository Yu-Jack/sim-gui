import React from 'react';
import { useDropzone } from 'react-dropzone';
import { Upload, Loader2 } from 'lucide-react';
import { useResumableUpload } from './useResumableUpload';

interface UploadAreaProps {
  workspaceName: string;
  onUploadComplete: () => void;
}

const progressText = (saved: number, total: number) => {
  const unit = total >= 1024 * 1024 ? 1024 * 1024 : total >= 1024 ? 1024 : 1;
  const label = unit === 1 ? 'bytes' : unit === 1024 ? 'KiB' : 'MiB';
  const format = (bytes: number) => unit === 1 ? String(bytes) : (bytes / unit).toFixed(1);
  return `${format(saved)} / ${format(total)} ${label}`;
};

export const UploadArea: React.FC<UploadAreaProps> = ({ workspaceName, onUploadComplete }) => {
  const { sessions, current, busy, message, error, upload, cancel, retryImport } =
    useResumableUpload(workspaceName, onUploadComplete);
  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    onDrop: (files) => { void upload(files); },
    disabled: busy,
  });

  return (
    <div className="space-y-4">
      <div
        {...getRootProps()}
        className={`border-2 border-dashed rounded-lg p-12 text-center transition-colors
          ${isDragActive ? 'border-indigo-500 bg-indigo-50' : 'border-gray-300 hover:border-indigo-400'}
          ${busy ? 'cursor-wait' : 'cursor-pointer'}`}
      >
        <input {...getInputProps()} />
        {busy ? <Loader2 className="mx-auto h-12 w-12 text-indigo-500 animate-spin" />
          : <Upload className="mx-auto h-12 w-12 text-gray-400" />}
        <p className="mt-2 text-sm text-gray-600" aria-live="polite">
          {busy ? message : 'Drag & drop a support bundle or kubeconfig, or click to select files'}
        </p>
        {!busy && <p className="mt-3 text-xs text-gray-500">Select all parts of a split bundle together.</p>}
        {current && (
          <div className="max-w-md mx-auto mt-4">
            <progress className="w-full" value={current.savedBytes} max={current.totalBytes} />
            <p className="text-xs text-gray-600">
              {progressText(current.savedBytes, current.totalBytes)} saved
              {' '}({Math.floor(current.savedBytes / current.totalBytes * 100)}%)
            </p>
          </div>
        )}
      </div>
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
      {!busy && sessions.map((session) => (
        <div key={session.id} className="rounded-lg border border-gray-200 bg-white p-4 text-sm">
          <p className="font-medium text-gray-800">
            {session.state === 'processing' ? 'Processing import...' :
              session.state === 'failed' ? 'Import failed' : 'Upload interrupted'}
          </p>
          <p className="mt-1 text-gray-600">
            {progressText(session.savedBytes, session.totalBytes)} saved.
            {session.state === 'uploading' && ' Select the original files again to resume.'}
            {session.error && ` ${session.error}`}
          </p>
          <p className="mt-1 text-xs text-gray-500 break-all">{session.files.map((file) => file.name).join(', ')}</p>
          {session.state === 'failed' && (
            <button type="button" className="mt-2 mr-4 text-sm text-indigo-700 underline" onClick={() => { void retryImport(session.id); }}>
              Retry import
            </button>
          )}
          {session.state !== 'processing' && (
            <button type="button" className="mt-2 text-sm text-red-700 underline" onClick={() => { void cancel(session.id); }}>
              Cancel upload
            </button>
          )}
        </div>
      ))}
    </div>
  );
};
