import { useEffect, useState } from 'react';

const still = new URL('../assets/sleeping-cat-still.webp', import.meta.url).href;
const motion = new URL('../assets/sleeping-cat-motion.webp', import.meta.url).href;
let motionFile: Promise<Blob> | undefined;

export function AuthPet() {
  const [playback, setPlayback] = useState(0);
  const [playbackUrl, setPlaybackUrl] = useState<string>();

  useEffect(() => {
    if (!playback) return;

    let active = true;
    let objectUrl: string | undefined;
    motionFile ??= fetch(motion).then(response => {
      if (!response.ok) throw new Error('Failed to load sleeping cat animation');
      return response.blob();
    }).catch(error => {
      motionFile = undefined;
      throw error;
    });

    void motionFile.then(file => {
      if (!active) return;
      // A fresh URL starts a new image animation even when the bytes are cached.
      objectUrl = URL.createObjectURL(file);
      setPlaybackUrl(objectUrl);
    }).catch(() => {
      if (active) setPlaybackUrl(undefined);
    });

    return () => {
      active = false;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [playback]);

  return (
    <div className="auth-pet">
      <button type="button" className="auth-pet-trigger" aria-label="让小猫动一下"
        onClick={() => {
          if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
            setPlayback(previous => previous + 1);
          }
        }}>
        <picture>
          <source media="(prefers-reduced-motion: reduce)" srcSet={still} />
          <img src={playbackUrl ?? still} width="160" height="129" alt="" />
        </picture>
      </button>
      <a className="auth-pet-credit" href="https://lottiefiles.com/page/license" target="_blank"
        rel="noreferrer" aria-label="MereCalm 动画的 Lottie Simple License">MereCalm · LottieFiles</a>
    </div>
  );
}
