import { defineConfig } from 'vitepress'

const configuredBase = process.env.VITEPRESS_BASE ?? '/'
const base = configuredBase.endsWith('/') ? configuredBase : `${configuredBase}/`
const siteUrl = 'https://laravel-go-image.wendelladriel.com'
const description = 'Intervention Image for Laravel Go'

export default defineConfig({
  title: 'Image for Laravel Go',
  description,
  base,
  cleanUrls: true,
  head: [
    ['link', { rel: 'icon', href: `${base}favicon.ico`, sizes: '48x48' }],
    ['link', { rel: 'icon', type: 'image/png', href: `${base}favicon-32x32.png`, sizes: '32x32' }],
    ['link', { rel: 'apple-touch-icon', href: `${base}apple-touch-icon.png` }],
    ['link', { rel: 'preconnect', href: 'https://fonts.googleapis.com' }],
    ['link', { rel: 'preconnect', href: 'https://fonts.gstatic.com', crossorigin: '' }],
    ['link', { rel: 'stylesheet', href: 'https://fonts.googleapis.com/css2?family=Manrope:wght@400;500;600;700;800&family=JetBrains+Mono:wght@400;500;600&display=swap' }],
    ['meta', { name: 'theme-color', content: '#00add8' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:title', content: 'Image for Laravel Go' }],
    ['meta', { property: 'og:description', content: description }],
    ['meta', { property: 'og:url', content: siteUrl }],
    ['meta', { property: 'og:image', content: `${siteUrl}/og.jpg` }],
    ['meta', { property: 'og:image:width', content: '1200' }],
    ['meta', { property: 'og:image:height', content: '630' }],
    ['meta', { property: 'og:image:alt', content: 'Image for Laravel Go' }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
    ['meta', { name: 'twitter:image', content: `${siteUrl}/og.jpg` }],
    ['meta', { name: 'twitter:title', content: 'Image for Laravel Go' }],
    ['meta', { name: 'twitter:description', content: description }],
  ],
  markdown: {
    theme: {
      light: 'github-light',
      dark: 'tokyo-night',
    },
  },
  themeConfig: {
    logo: '/icon.png',
    nav: [
      { text: 'Guide', link: '/getting-started/installation' },
      { text: 'Performance', link: '/reference/performance' },
      { text: 'Go reference', link: 'https://pkg.go.dev/github.com/WendellAdriel/laravel-go-image' },
    ],
    sidebar: [
      { text: 'Overview', link: '/overview' },
      {
        text: 'Getting Started',
        items: [
          { text: 'Installation', link: '/getting-started/installation' },
          { text: 'Configuration', link: '/getting-started/configuration' },
          { text: 'Changelog', link: '/getting-started/changelog' },
        ],
      },
      {
        text: 'The Basics',
        items: [
          { text: 'Reading Images', link: '/basics/reading-images' },
          { text: 'Image Information', link: '/basics/image-information' },
          { text: 'Resizing and Cropping', link: '/basics/resizing' },
          { text: 'Effects', link: '/basics/effects' },
          { text: 'Inserting, Drawing, and Text', link: '/basics/drawing' },
          { text: 'Animations', link: '/basics/animations' },
          { text: 'Encoding and Responses', link: '/basics/encoding' },
        ],
      },
      {
        text: 'Reference',
        items: [
          { text: 'Colors and Positions', link: '/reference/colors-and-positions' },
          { text: 'Errors', link: '/reference/errors' },
          { text: 'Coming from Intervention Image', link: '/reference/intervention' },
          { text: 'Performance', link: '/reference/performance' },
        ],
      },
    ],
    search: {
      provider: 'local',
    },
    outline: [2, 3],
    socialLinks: [
      { icon: 'github', link: 'https://github.com/WendellAdriel/laravel-go-image' },
    ],
    editLink: {
      pattern: 'https://github.com/WendellAdriel/laravel-go-image/edit/main/docs/:path',
      text: 'Edit this page on GitHub',
    },
    footer: {
      message: 'Released under the MIT License.',
      copyright: 'Copyright © Wendell Adriel',
    },
  },
})
