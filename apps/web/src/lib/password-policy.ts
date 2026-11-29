export const MIN_PASSWORD_LENGTH = 8;
export const MAX_PASSWORD_LENGTH = 128;
export const PASSWORD_LENGTH_HINT =
	`Use at least ${MIN_PASSWORD_LENGTH} characters. A longer passphrase is okay.`;

export function getPasswordLengthError(password: string): string | null {
	const length = [...password].length;
	if (length < MIN_PASSWORD_LENGTH) {
		return `Use at least ${MIN_PASSWORD_LENGTH} characters.`;
	}
	if (length > MAX_PASSWORD_LENGTH) {
		return `Use ${MAX_PASSWORD_LENGTH} characters or fewer.`;
	}
	return null;
}
