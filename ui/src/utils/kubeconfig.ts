export const buildKubeconfigCurlCommand = (origin: string, url: string, output: string): string => {
  const curlOptions = origin.startsWith('https://') ? '--fail --silent --show-error -k' : '--fail --silent --show-error';
  return `curl ${curlOptions} -o ${output} ${origin}${url}`;
};
