// The only place on the landing page that holds the product name, addresses and launch state.
// scripts/check-name.mjs refuses the name anywhere else in src.
export const product = {
  /** Working name, not final. */
  name: 'VietClass',
  site: 'https://vietedu-landing.pages.dev',
  guide: 'https://vietedu-help.pages.dev',
  /** Where "Đăng ký dùng thử" goes. While null the page shows no sign-up button. */
  signupUrl: /** @type {string | null} */ (null),
  /** Whether search engines may list the page. Turn on when the product opens to everyone. */
  indexed: false,
}

/** @param {string} path path of a guide page, such as /hoc-phi/chot-thang/ */
export const guide = (path = '/') => product.guide + path
