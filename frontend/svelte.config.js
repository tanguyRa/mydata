import adapter from '@sveltejs/adapter-static';

// The web UI is a static client of a trusted replica (ADR-0007):
// built as a single-page app, served by the VPS and by every main storage.
const config = {
  kit: {
    adapter: adapter({ fallback: 'index.html' })
  }
};

export default config;
