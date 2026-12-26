/** Requests to a CA include waiting for DNS changes, so they can take minutes */
export const acmeTimeout = 15 * 60_000

export const defaultCA = 'Let\'s Encrypt'

export const eabDirectories: Record<string, string> = {
  ZeroSSL: 'https://acme.zerossl.com/v2/DV90',
}
