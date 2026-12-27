// Central commercial & support configuration shared by the Chinese and English sites.
// Keep supportEmail identical to Creem Dashboard -> Settings -> Business Details.

export const SITE_CONFIG = {
  supportEmail: 'support@deepen.dev',
  priceDisplay: '$9.9',
  trialDays: 7,
  deviceLimit: 3,
  refundDays: 14,

  // Set to 'https://www.creem.io/product/prod_17hXuFba0OepHF5O3aNpEM' once Creem approves the
  // store; until then that page shows a payment error. Pricing buttons marked
  // [data-creem-buy] then open the checkout directly.
  creemCheckoutUrl: '',

  // Replace with your direct signed macOS .dmg asset URL once uploaded to Releases.
  macDownloadUrl: 'https://github.com/DeepenLau/HamClip/releases',
  testflightUrl: 'https://testflight.apple.com/join/SgCCxzg9',
};
