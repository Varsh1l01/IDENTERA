export const MIN_PASSWORD_CHARS = 8;
export const MAX_PASSWORD_BYTES = 72;

/** Server limit is 72 bytes (bcrypt); non-English characters use 2-4 bytes each. */
export function passwordByteLength(password: string): number {
  return new TextEncoder().encode(password.trim()).length;
}

export const PASSWORD_TOO_LONG_MESSAGE =
  'Password is too long (max 72 bytes; non-English characters count as 2-4 bytes each)';
