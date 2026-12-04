export const buildKubeconfigCurlCommand = (origin: string, url: string, output: string): string => {
  const curlOptions = origin.startsWith('https://') ? '-s -k' : '-s';
  return `curl ${curlOptions} -o ${output} ${origin}${url}`;
};
