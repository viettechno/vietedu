import { defineConfig } from 'astro/config'
import starlight from '@astrojs/starlight'
import { unified } from '@astrojs/markdown-remark'
import mermaid from 'astro-mermaid'
import { docsLinks, dropTitleHeading } from './src/plugins/docs-links.mjs'

export default defineConfig({
  // Internal site behind Cloudflare Access, see README.md.
  site: 'https://vietedu-docs.pages.dev',
  markdown: { processor: unified({ rehypePlugins: [docsLinks, dropTitleHeading] }) },
  integrations: [
    mermaid({ theme: 'neutral', autoTheme: true }),
    starlight({
      title: 'Tài liệu VietEdu',
      customCss: ['./src/styles/custom.css'],
      locales: { root: { label: 'Tiếng Việt', lang: 'vi' } },
      head: [{ tag: 'meta', attrs: { name: 'robots', content: 'noindex, nofollow' } }],
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/viettechno/vietedu' }],
      // Slugs are the file names in docs/vi without dots. A new document needs a line here, except in kiem-thu.
      sidebar: [
        'index',
        'prd-v12',
        'thiet-ke-ky-thuat',
        'goi-dich-vu',
        'van-hanh',
        { label: 'Kiểm thử', items: [{ autogenerate: { directory: 'kiem-thu' } }] },
        'phien-ban',
      ],
    }),
  ],
})
