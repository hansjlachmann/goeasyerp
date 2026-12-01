/** What the About dialog shows (GET /api/about): nothing about the installation itself */
export interface AboutInfo {
	version: string;
	build: number;
	license: string;
	website: string;
	contact_email: string;
	release_notes_url: string;
}

/** A mailto link to the support address with a subject (the version in it) */
export function supportMailto(email: string, subject: string): string {
	return `mailto:${email}?subject=${encodeURIComponent(subject)}`;
}

/** The website as shown: without the scheme and a trailing slash */
export function displayUrl(url: string): string {
	return url.replace(/^https?:\/\//, '').replace(/\/$/, '');
}
