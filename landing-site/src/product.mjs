// The only place on the landing page that holds the product name, addresses and launch state.
// scripts/check-name.mjs refuses the name anywhere else in src.
export const product = {
  name: 'Viettechno Edu',
  site: 'https://edu.viettechno.com',
  guide: 'https://help-edu.viettechno.com',
  /** Where "Đăng ký dùng thử" goes. While null the page shows no sign-up button. */
  signupUrl: /** @type {string | null} */ ('https://zalo.me/0938038621'),
  contact: { phone: '0938038621', zalo: 'https://zalo.me/0938038621', email: 'support@viettechno.com' },
  /** Whether search engines may list the page. Turn on when the product opens to everyone. */
  indexed: false,
}

/** @param {string} path path of a guide page, such as /hoc-phi/chot-thang/ */
export const guide = (path = '/') => product.guide + path
