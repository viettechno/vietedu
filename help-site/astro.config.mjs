import starlight from '@astrojs/starlight'
import { defineConfig } from 'astro/config'
import starlightLinksValidator from 'starlight-links-validator'
import { product } from './src/product.mjs'

export default defineConfig({
  site: product.site,
  devToolbar: { enabled: false },
  integrations: [
    starlight({
      plugins: [starlightLinksValidator()],
      title: `Hướng dẫn ${product.name}`,
      description: 'Hướng dẫn từng bước quản lý học sinh, lớp học, điểm danh và học phí cho trung tâm và giáo viên.',
      favicon: '/icon-192.png',
      defaultLocale: 'root',
      locales: { root: { label: 'Tiếng Việt', lang: 'vi' } },
      customCss: ['./src/styles/theme.css'],
      components: { PageTitle: './src/components/PageTitle.astro' },
      lastUpdated: true,
      head: [
        { tag: 'link', attrs: { rel: 'apple-touch-icon', href: '/icon-192.png' } },
        { tag: 'meta', attrs: { name: 'theme-color', content: '#0f766e' } },
        ...(product.indexed ? [] : [{ tag: 'meta', attrs: { name: 'robots', content: 'noindex' } }]),
      ],
      sidebar: [
        {
          label: 'Bắt đầu',
          items: [
            'bat-dau/tong-quan',
            'bat-dau/tai-khoan',
            'bat-dau/tao-noi-day',
            'bat-dau/nhan-vien',
            'bat-dau/vai-tro',
            'bat-dau/goi-dich-vu',
            'bat-dau/xuat-du-lieu',
            'bat-dau/dien-thoai',
          ],
        },
        {
          label: 'Học sinh',
          items: [
            'hoc-sinh/them-hoc-sinh',
            'hoc-sinh/nhap-excel',
            'hoc-sinh/dong-y-phu-huynh',
            'hoc-sinh/ho-so',
            'hoc-sinh/moi-phu-huynh',
            'hoc-sinh/xuat-xoa-ho-so',
          ],
        },
        {
          label: 'Lớp và lịch học',
          items: [
            'lop/tao-lop',
            'lop/nhap-excel',
            'lop/ghi-danh',
            'lop/lich-hoc',
            'lop/chuyen-lop-tam-nghi',
            'lop/ket-thuc-lop',
          ],
        },
        { label: 'Điểm danh', items: ['diem-danh/diem-danh', 'diem-danh/hoc-bu'] },
        {
          label: 'Học phí',
          items: [
            'hoc-phi/cach-tinh',
            'hoc-phi/hoc-phi-cua-lop',
            'hoc-phi/chot-thang',
            'hoc-phi/goi-buoi-va-khoa',
            'hoc-phi/tai-khoan-nhan-tien',
            'hoc-phi/nhac-phi',
            'hoc-phi/ghi-tien',
            'hoc-phi/cong-no',
            'hoc-phi/nghi-giua-chung',
          ],
        },
        { label: 'Dành cho phụ huynh', items: ['phu-huynh/nhan-link', 'phu-huynh/xem-lich-va-hoc-phi'] },
        { label: 'Trợ giúp', items: ['tro-giup/cau-hoi-thuong-gap', 'tro-giup/thong-bao-loi'] },
      ],
    }),
  ],
})
