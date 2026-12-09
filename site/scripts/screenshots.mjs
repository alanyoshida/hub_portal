// Captures the portal screens for the README and the site. Run through
// scripts/screenshots.sh, which seeds the demonstration data and opens the
// port-forwards; HUB_URL is the Hub's address and SYSTEMS_URL the pattern of
// the systems' own addresses, as in the gateway's HUB_SYSTEMS_URL.
//
//   node scripts/screenshots.mjs <output dir>
import { chromium } from 'playwright';
import { mkdirSync } from 'node:fs';
import { join, resolve } from 'node:path';

const hub = process.env.HUB_URL ?? 'http://localhost:18300';
const systemsURL = process.env.SYSTEMS_URL ?? 'http://{rota}.localhost:18300';
const system = (route) => systemsURL.replace('{rota}', route);
const out = resolve(process.argv[2] ?? 'screens');
const password = 'dev-senha-123'; // the development realm's password (deploy/local/keycloak)
const only = process.env.ONLY?.split(',');
mkdirSync(out, { recursive: true });

const browser = await chromium.launch();

async function as(username, viewport = { width: 1440, height: 900 }) {
	const context = await browser.newContext({
		viewport,
		deviceScaleFactor: 2,
		locale: 'pt-BR',
		timezoneId: 'America/Sao_Paulo',
		reducedMotion: 'reduce',
	});
	const page = await context.newPage();
	await page.goto(hub + '/');
	await page.fill('#username', username);
	await page.fill('#password', password);
	await page.click('#kc-login');
	await page.waitForURL(hub + '/**');
	await page.waitForLoadState('networkidle');
	return page;
}

async function shot(page, name, { full = false } = {}) {
	if (only && !only.includes(name)) return;
	await page.waitForLoadState('networkidle');
	await page.evaluate(() => document.fonts.ready);
	await page.screenshot({ path: join(out, name + '.png'), fullPage: full });
	console.log('  ' + name);
}

// open goes to a path of the Hub or to a full address, such as a system's.
async function open(page, path, ready) {
	await page.goto(path.startsWith('http') ? path : hub + path);
	if (ready) await page.getByText(ready, { exact: false }).first().waitFor();
	await page.waitForLoadState('networkidle');
}

const systems = async (page) => (await (await page.request.get(hub + '/api/my-systems')).json()).systems ?? [];

// Carla: the person who uses the systems.
{
	const page = await as('carla.usuaria');
	await open(page, '/', 'Cadastro de Pets');
	await shot(page, 'urgente');
	const ok = page.getByRole('button', { name: 'Entendi' });
	if (await ok.count()) await ok.first().click();
	await page.waitForTimeout(300);
	await shot(page, 'inicio');
	await open(page, '/notificacoes', 'Rex precisa da vacina anual');
	await shot(page, 'notificacoes');

	// The Hub menu inside the example system, at its own address, entered
	// through the Hub: the icon lives in a closed shadow root, so it is
	// clicked where it is drawn.
	await open(page, system('cadastro-pets') + '/', 'Rex');
	await page.waitForTimeout(500);
	const host = page.locator('hub-menu, [data-hub-menu-host]').first();
	let box = (await host.count()) ? await host.boundingBox() : null;
	if (!box || box.width < 10) box = { x: 1440 - 24 - 44, y: 900 - 24 - 44, width: 44, height: 44 };
	await page.mouse.click(box.x + 22, box.y + 22);
	await page.waitForTimeout(400);
	await shot(page, 'menu');
	await page.context().close();
}

// Ana: Hub admin.
{
	const page = await as('ana.admin');
	await open(page, '/admin/sistemas', 'Estoque da Farmácia');
	await page.getByRole('tab', { name: /Todos/ }).click();
	await shot(page, 'sistemas');
	await page.getByRole('tab', { name: /Pendentes/ }).click();
	await page.getByRole('row', { name: /Estoque da Farmácia/ }).getByRole('button', { name: /Aprovar/ }).click();
	await page.waitForTimeout(300);
	await shot(page, 'aprovar');

	await open(page, '/admin/chaves', 'pipeline-agenda');
	await shot(page, 'chaves');

	await open(page, '/admin/auditoria', 'Ana Admin');
	await shot(page, 'auditoria');

	await open(page, '/admin/notificacoes', 'Novo protocolo de vacinas');
	await shot(page, 'enviar-notificacao');

	// Ana has no role in the example: on the way in, the Hub answers with
	// its own page.
	await open(page, system('cadastro-pets') + '/', 'Sem acesso');
	await shot(page, 'sem-acesso');
	await page.context().close();
}

// Bruno: owner of the example.
{
	const page = await as('bruno.dono');
	await open(page, '/meus-sistemas', 'Cadastro de Pets');
	await shot(page, 'meus-sistemas');
	const pets = (await systems(page)).find((s) => s.route === 'cadastro-pets');
	await open(page, `/sistemas/${pets.id}/acesso`, 'Atendimento');
	await shot(page, 'acesso');
	await shot(page, 'acesso-completo', { full: true });
	await page.context().close();

	// A closer look at the roles, for the site's first screen.
	const close = await as('bruno.dono', { width: 1040, height: 640 });
	await open(close, `/sistemas/${pets.id}/acesso`, 'Atendimento');
	await close.getByRole('heading', { name: 'Roles' }).evaluate((h) => window.scrollTo(0, h.getBoundingClientRect().top + window.scrollY - 24));
	await shot(close, 'acesso-roles');
	await close.context().close();
}

await browser.close();
