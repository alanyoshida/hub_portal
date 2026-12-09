// Draws the Hub architecture diagram as SVG, in Portuguese and English,
// into docs/assets/ (used by the README and by the site).
//
//   node site/scripts/architecture.mjs
//
// Numbers on the arrows match the legend in the README and in the site's
// architecture page.
import { writeFileSync, mkdirSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const out = join(dirname(fileURLToPath(import.meta.url)), '..', '..', 'docs', 'assets');

const C = {
	paper: '#f2f3ef', raised: '#fbfbf9', sunk: '#e7e9e3', ink: '#1d1f24', ink2: '#474b54',
	ink3: '#62666f', rule: '#d3d6cf', strong: '#8f939b', stamp: '#5b3fa0',
};
const SANS = 'system-ui, -apple-system, Segoe UI, Roboto, Noto Sans, Liberation Sans, sans-serif';
const MONO = 'ui-monospace, SF Mono, Cascadia Mono, JetBrains Mono, Liberation Mono, Menlo, monospace';

const T = {
	pt: {
		title: 'Arquitetura do Hub',
		person: ['Pessoa', 'no navegador'],
		pipeline: ['Pipeline', 'de cada sistema'],
		keycloak: ['Keycloak', 'login OIDC'],
		ad: ['AD', 'grupos'],
		hub: 'NAMESPACE HUB',
		gateway: ['hub-gateway', 'duas réplicas · única entrada', ':18000 público · :18002 interno'],
		admin: ['hub-admin', 'API e aplicação web', ':18001'],
		systems: 'SISTEMAS · UM NAMESPACE CADA',
		s1: ['cadastro-pets', 'Go · exemplo'],
		s2: ['agenda', 'Python · piloto'],
		s3: ['seu sistema', 'qualquer stack, pelo template'],
		sysNote: ['Cada um na própria origem,', '<rota>.sistemas. Só o gateway alcança', 'os sistemas e o admin (NetworkPolicy).'],
		postgres: ['Postgres', 'sessões, sistemas, roles,', 'auditoria, notificações'],
		openfga: ['OpenFGA', 'um store por sistema'],
	},
	en: {
		title: 'Hub architecture',
		person: ['Person', 'in the browser'],
		pipeline: ['Pipeline', 'of each system'],
		keycloak: ['Keycloak', 'OIDC login'],
		ad: ['AD', 'groups'],
		hub: 'HUB NAMESPACE',
		gateway: ['hub-gateway', 'two replicas · single entry', ':18000 public · :18002 internal'],
		admin: ['hub-admin', 'API and web app', ':18001'],
		systems: 'SYSTEMS · ONE NAMESPACE EACH',
		s1: ['cadastro-pets', 'Go · example'],
		s2: ['agenda', 'Python · pilot'],
		s3: ['your system', 'any stack, from the template'],
		sysNote: ['Each at an origin of its own,', '<route>.systems. Only the gateway reaches', 'the systems and the admin (NetworkPolicy).'],
		postgres: ['Postgres', 'sessions, systems, roles,', 'audit log, notifications'],
		openfga: ['OpenFGA', 'one store per system'],
	},
};

const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

function box(x, y, w, h, lines, { strong = false, dashed = false, fill = C.raised, mono = [] } = {}) {
	const border = strong
		? `stroke="${C.ink}" stroke-width="2"`
		: `stroke="${C.strong}" stroke-width="1"${dashed ? ' stroke-dasharray="6 4"' : ''}`;
	let s = `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="2" fill="${fill}" ${border}/>`;
	const [title, ...rest] = lines;
	s += `<text x="${x + 16}" y="${y + 30}" font-family="${SANS}" font-size="17" font-weight="700" fill="${C.ink}">${esc(title)}</text>`;
	rest.forEach((line, i) => {
		const isMono = mono.includes(i + 1);
		s += `<text x="${x + 16}" y="${y + 52 + i * 19}" font-family="${isMono ? MONO : SANS}" font-size="13" fill="${isMono ? C.ink2 : C.ink3}">${esc(line)}</text>`;
	});
	return s;
}

function frame(x, y, w, h, label) {
	return `<rect x="${x}" y="${y}" width="${w}" height="${h}" fill="none" stroke="${C.ink}" stroke-width="2"/>` +
		`<rect x="${x + 16}" y="${y - 9}" width="${label.length * 8.2 + 16}" height="18" fill="${C.paper}"/>` +
		`<text x="${x + 24}" y="${y + 4}" font-family="${SANS}" font-size="12" font-weight="700" letter-spacing="0.08em" fill="${C.ink}">${esc(label)}</text>`;
}

function edge(points, n, at, { both = false } = {}) {
	const d = points.map(([x, y], i) => `${i ? 'L' : 'M'}${x} ${y}`).join(' ');
	let s = `<path d="${d}" fill="none" stroke="${C.ink2}" stroke-width="1.5" marker-end="url(#arrow)"${both ? ' marker-start="url(#arrow-start)"' : ''}/>`;
	const [mx, my] = at;
	s += `<rect x="${mx - 14}" y="${my - 10}" width="28" height="20" rx="2" fill="${C.ink}"/>`;
	s += `<text x="${mx}" y="${my + 4.5}" text-anchor="middle" font-family="${MONO}" font-size="12" font-weight="700" fill="${C.paper}">${String(n).padStart(2, '0')}</text>`;
	return s;
}

function svg(t) {
	const W = 1280, H = 768;
	let s = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${H}" width="${W}" height="${H}" role="img" aria-labelledby="t">`;
	s += `<title id="t">${esc(t.title)}</title>`;
	s += `<defs>
<marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto"><path d="M0 0 L10 5 L0 10 z" fill="${C.ink2}"/></marker>
<marker id="arrow-start" viewBox="0 0 10 10" refX="1" refY="5" markerWidth="8" markerHeight="8" orient="auto"><path d="M10 0 L0 5 L10 10 z" fill="${C.ink2}"/></marker>
</defs>`;
	s += `<rect width="${W}" height="${H}" fill="${C.paper}"/>`;

	// Outside the Hub.
	s += box(32, 220, 200, 76, t.person);
	s += box(32, 400, 200, 76, t.pipeline);
	s += box(372, 32, 220, 76, t.keycloak);
	s += box(652, 32, 160, 76, t.ad, { fill: C.sunk });
	s += `<path d="M592 70 L652 70" stroke="${C.strong}" stroke-width="1.5" stroke-dasharray="4 4"/>`;

	// The Hub.
	s += frame(340, 168, 492, 412, t.hub);
	s += box(372, 212, 428, 120, t.gateway, { strong: true, mono: [2] });
	s += box(372, 428, 288, 100, t.admin, { mono: [2] });

	// Systems.
	s += frame(920, 168, 328, 412, t.systems);
	s += box(944, 212, 280, 72, t.s1);
	s += box(944, 300, 280, 72, t.s2);
	s += box(944, 388, 280, 72, t.s3, { dashed: true, fill: C.paper });
	t.sysNote.forEach((line, i) => {
		s += `<text x="944" y="${506 + i * 19}" font-family="${SANS}" font-size="13" fill="${C.ink3}">${esc(line)}</text>`;
	});

	// Data.
	s += box(372, 636, 240, 100, t.postgres);
	s += box(640, 636, 192, 100, t.openfga);

	// Arrows, numbered as in the legend.
	s += edge([[232, 258], [370, 258]], 1, [300, 258]);
	s += edge([[482, 210], [482, 110]], 2, [482, 140], { both: true });
	s += edge([[516, 332], [516, 426]], 3, [516, 380]);
	s += edge([[800, 240], [918, 240]], 4, [860, 240]);
	s += edge([[920, 304], [802, 304]], 5, [860, 304]);
	s += edge([[232, 438], [296, 438], [296, 306], [370, 306]], 6, [296, 372]);
	s += edge([[770, 332], [770, 634]], 7, [770, 480]);
	s += edge([[660, 500], [706, 500], [706, 634]], 8, [706, 604]);
	s += edge([[452, 528], [452, 634]], 9, [452, 604]);
	s += edge([[372, 320], [356, 320], [356, 686], [370, 686]], 9, [356, 604]);

	return s + '</svg>\n';
}

mkdirSync(out, { recursive: true });
for (const lang of ['pt', 'en']) {
	writeFileSync(join(out, `architecture.${lang}.svg`), svg(T[lang]));
}
console.log(`diagramas em ${out}`);
