// A company as listed by GET /api/auth/companies. `name` is the technical key (it
// prefixes the company's tables and is what the session stores); `display_name` is
// what users see (Display Name) and may be blank.
export interface CompanyInfo {
	name: string;
	display_name: string;
}

// The name to show for a company: its display name, else its technical name.
export function companyLabel(company: CompanyInfo | undefined, fallback = ''): string {
	if (!company) return fallback;
	return company.display_name?.trim() || company.name;
}

// Label for a technical company name, looked up in a loaded company list.
export function companyLabelFor(companies: CompanyInfo[], name: string): string {
	return companyLabel(
		companies.find((c) => c.name === name),
		name
	);
}

// Case-insensitive filter on display name and technical name.
export function filterCompanies(companies: CompanyInfo[], filter: string): CompanyInfo[] {
	const q = filter.trim().toLowerCase();
	if (!q) return companies;
	return companies.filter(
		(c) => c.name.toLowerCase().includes(q) || (c.display_name ?? '').toLowerCase().includes(q)
	);
}

// The technical name a new company gets from its display name, as a suggestion the user may
// change: lower case, æ/ø/å and other accented letters spelled with a–z, every other run of
// characters one "_", at most 50 characters. The server checks the name it is given
// (2–50 characters a–z, 0–9, _ and -); a display name without letters or digits gives ''.
export function suggestCompanyName(displayName: string): string {
	const spelled = displayName
		.toLowerCase()
		.replace(/æ/g, 'ae')
		.replace(/ø/g, 'oe')
		.replace(/å/g, 'aa')
		.replace(/ß/g, 'ss')
		.normalize('NFD')
		.replace(/[̀-ͯ]/g, '');
	const name = spelled.replace(/[^a-z0-9-]+/g, '_').replace(/^[_-]+|[_-]+$/g, '');
	return name.slice(0, 50).replace(/[_-]+$/, '');
}
