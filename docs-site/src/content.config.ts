import { defineCollection } from 'astro:content'
import { glob } from 'astro/loaders'
import { docsSchema } from '@astrojs/starlight/schema'
import { fileURLToPath } from 'node:url'

// The documents stay in docs/vi, readable on GitHub as they are. The site only renders them.
export const collections = {
  docs: defineCollection({
    loader: glob({ pattern: '**/*.md', base: fileURLToPath(new URL('../../docs/vi', import.meta.url)) }),
    schema: docsSchema(),
  }),
}
