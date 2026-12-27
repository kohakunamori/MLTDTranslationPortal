import { render } from 'preact';
import { useEffect } from 'preact/hooks';
import { Shell } from './Shell.tsx';
import './styles/layers.css';
import './official/share.css';
import './app.css';

function Portal() {
  useEffect(() => {
    let disposed = false;
    let stop: (() => void) | undefined;
    void import('./app.ts').then(async (controller) => {
      if (disposed) return;
      stop = controller.stopPortal;
      await controller.startPortal();
    }).catch((error: unknown) => {
      if (disposed) return;
      const detail = document.getElementById('fatal-detail');
      const fatal = document.getElementById('fatal');
      if (detail) detail.textContent = error instanceof Error ? error.message : String(error);
      if (fatal) fatal.hidden = false;
    });
    return () => { disposed = true; stop?.(); };
  }, []);
  return <Shell />;
}

const root = document.getElementById('portal-root');
if (!root) throw new Error('Missing portal-root');
render(<Portal />, root);
