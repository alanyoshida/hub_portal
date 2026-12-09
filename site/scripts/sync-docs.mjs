// Brings the repository's documentation into the site, so docs/ stays the
// single source: each docs/*.md (and the template's AGENTS.md) becomes a
// page under /docs/, and docs/assets/ is copied next to it. Runs before
// `astro dev` and `astro build`; the output is not committed.
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const repo = join(site, '..');
const pages = join(site, 'src', 'content', 'docs', 'docs');
const assets = join(site, 'src', 'assets', 'hub');
const blob = 'https://github.com/alanyoshida/hub_portal/blob/main/';

rmSync(pages, { recursive: true, force: true });
rmSync(assets, { recursive: true, force: true });
mkdirSync(pages, { recursive: true });
cpSync(join(repo, 'docs', 'assets'), assets, { recursive: true });

const sources = readdirSync(join(repo, 'docs'))
	.filter((f) => f.endsWith('.md'))
	.map((f) => ({ file: join(repo, 'docs', f), slug: basename(f, '.md'), from: 'docs/' + f, base: blob + 'docs/' }));
sources.push({
	file: join(repo, 'templates', 'hub-system', 'AGENTS.md'), slug: 'contract', from: 'templates/hub-system/AGENTS.md',
	base: 'https://github.com/alanyoshida/hub-system-template/blob/main/',
	title: 'O contrato dos sistemas (AGENTS.md)',
});
const slugs = new Set(sources.map((s) => s.slug));

for (const { file, slug, from, base, title: fixedTitle } of sources) {
	let md = readFileSync(file, 'utf8');
	const h1 = md.match(/^# (.+)$/m);
	const title = fixedTitle ?? (h1 ? h1[1].trim() : slug);
	if (h1) md = md.replace(h1[0] + '\n', '');
	// The first paragraph is the page description.
	const first = md.split(/\n\s*\n/).map((p) => p.trim()).find((p) => p && !/^[#|`!<-]/.test(p)) ?? '';
	const description = first.replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/[`*]/g, '').replace(/\s+/g, ' ').replace(/^(.{40,}?[.:])\s.*$/, '$1');

	md = md
		// The template links to the Hub's docs on GitHub; on the site they are pages.
		.replace(/\]\(https:\/\/github\.com\/alanyoshida\/hub_portal\/blob\/main\/docs\/([a-z-]+)\.md(#[^)]*)?\)/g,
			(m, name, hash = '') => (slugs.has(name) ? `](../${name}/${hash})` : m))
		.replace(/\]\(\.\.\/templates\/hub-system\/AGENTS\.md\)/g, '](../contract/)')
		// Links between docs: authz-api.md -> ../authz-api/
		.replace(/\]\(([a-z-]+)\.md(#[^)]*)?\)/g, (m, name, hash = '') => (slugs.has(name) ? `](../${name}/${hash})` : m))
		// Mentions as code: `docs/authz-api.md` -> link
		.replace(/`docs\/([a-z-]+)\.md`/g, (m, name) => (slugs.has(name) ? `[docs/${name}.md](../${name}/)` : m))
		// Images from docs/assets.
		.replace(/\]\(assets\//g, '](../../../assets/hub/')
		// Other relative links point at the repository.
		.replace(/\]\((?!https?:|#|\.\.\/[a-z-]+\/|\.\.\/\.\.\/)([^)]+)\)/g, (m, path) => `](${new URL(path, base)})`);

	const front = `---\ntitle: ${JSON.stringify(title)}\ndescription: ${JSON.stringify(description)}\neditUrl: ${JSON.stringify(blob + from)}\n---\n\n`;
	writeFileSync(join(pages, slug + '.md'), front + md);
}
console.log(`${sources.length} páginas de documentação sincronizadas`);
