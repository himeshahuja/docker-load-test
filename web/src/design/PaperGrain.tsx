import { useId } from 'react';

export function PaperGrain() {
  const uid = useId().replace(/:/g, '');
  return (
    <>
      <svg aria-hidden="true" className="grain grain--tooth" xmlns="http://www.w3.org/2000/svg">
        <filter id={`grain-${uid}`} x="0" y="0" width="100%" height="100%">
          <feTurbulence type="fractalNoise" baseFrequency={0.85} numOctaves={3} seed={4} stitchTiles="stitch" />
          <feColorMatrix type="matrix" values="0 0 0 0 .34  0 0 0 0 .28  0 0 0 0 .18  0 0 0 1.5 -.55" />
        </filter>
        <rect width="100%" height="100%" filter={`url(#grain-${uid})`} />
      </svg>
      <svg aria-hidden="true" className="grain grain--fiber" xmlns="http://www.w3.org/2000/svg">
        <filter id={`fiber-${uid}`} x="0" y="0" width="100%" height="100%">
          <feTurbulence type="fractalNoise" baseFrequency="0.008 0.5" numOctaves={2} seed={11} stitchTiles="stitch" />
          <feColorMatrix type="matrix" values="0 0 0 0 .95  0 0 0 0 .91  0 0 0 0 .8  0 0 0 2.2 -1.05" />
        </filter>
        <rect width="100%" height="100%" filter={`url(#fiber-${uid})`} />
      </svg>
    </>
  );
}
