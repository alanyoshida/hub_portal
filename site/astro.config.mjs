// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

const repo = 'https://github.com/alanyoshida/hub_portal';

// https://astro.build/config
export default defineConfig({
	site: 'https://alanyoshida.github.io',
	base: '/hub_portal',
	trailingSlash: 'always',
	integrations: [
		starlight({
			title: 'Hub',
			description:
				'Porta de entrada única dos sistemas internos: login pelo Keycloak, autorização central no OpenFGA e um contrato que qualquer stack cumpre.',
			favicon: '/favicon.svg',
			defaultLocale: 'root',
			locales: {
				root: { label: 'Português', lang: 'pt-BR' },
				en: { label: 'English', lang: 'en' },
			},
			social: [{ icon: 'github', label: 'GitHub', href: repo }],
			editLink: { baseUrl: repo + '/edit/main/' },
			lastUpdated: false,
			customCss: ['./src/styles/hub.css'],
			components: { Hero: './src/components/Hero.astro' },
			expressiveCode: {
				themes: ['min-light', 'min-dark'],
				styleOverrides: {
					borderRadius: '2px',
					borderColor: 'var(--hub-rule-strong)',
					codeFontFamily: 'var(--sl-font-mono)',
					uiFontFamily: 'var(--sl-font)',
					frames: { shadowColor: 'transparent', editorActiveTabIndicatorTopColor: 'var(--hub-ink)' },
				},
			},
			sidebar: [
				{
					label: 'Conhecer',
					translations: { en: 'Overview' },
					items: [
						{ label: 'Arquitetura', translations: { en: 'Architecture' }, slug: 'docs/architecture' },
						{ label: 'Telas do portal', translations: { en: 'Portal screens' }, slug: 'docs/portal' },
					],
				},
				{
					label: 'Para times de sistemas',
					translations: { en: 'For system teams' },
					items: [
						{ label: 'O contrato (AGENTS.md)', translations: { en: 'The contract (AGENTS.md)' }, slug: 'docs/contract' },
						{ label: 'Arquivos do contrato', translations: { en: 'Contract files' }, slug: 'docs/contract-files' },
						{ label: 'Modelo de permissões', translations: { en: 'Permission model' }, slug: 'docs/permission-model' },
						{ label: 'Token de identidade', translations: { en: 'Identity token' }, slug: 'docs/identity-token' },
						{ label: 'API de autorização', translations: { en: 'Authorization API' }, slug: 'docs/authz-api' },
						{ label: 'API de registro', translations: { en: 'Registration API' }, slug: 'docs/registration-api' },
						{ label: 'Menu do Hub', translations: { en: 'Hub menu' }, slug: 'docs/hub-menu' },
						{ label: 'Notificações', translations: { en: 'Notifications' }, slug: 'docs/notifications' },
						{
							label: 'Repositório template',
							translations: { en: 'Template repository' },
							link: 'https://github.com/alanyoshida/hub-system-template',
							attrs: { target: '_blank', rel: 'noopener' },
						},
					],
				},
				{
					label: 'Desenvolver o Hub',
					translations: { en: 'Developing the Hub' },
					items: [{ label: 'Desenvolvimento', translations: { en: 'Development' }, slug: 'docs/development' }],
				},
			],
		}),
	],
});
