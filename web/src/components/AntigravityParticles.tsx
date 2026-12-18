import React, { useEffect, useRef } from 'react';

interface OrbitalParticle {
  ring: number;
  baseAngle: number;
  speed: number;
  radialOffset: number;
  phase: number;
  length: number;
  color: string;
  alpha: number;
  dx: number;
  dy: number;
}

interface AntigravityParticlesProps {
  className?: string;
}

/**
 * 秩序感 Antigravity 轨道微粒场：
 * 沿多层同心椭圆轨道缓慢旋转，仅在开放留白区域呼吸流动，
 * 鼠标靠近时产生轻柔的弹性排斥并回弹归位，不遮挡文字与表单。
 */
export const AntigravityParticles: React.FC<AntigravityParticlesProps> = ({
  className = '',
}) => {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const reducedMotion =
      typeof window !== 'undefined' &&
      window.matchMedia &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    let width = 0;
    let height = 0;
    let rafId = 0;
    let time = 0;
    const pointer = { x: -9999, y: -9999, active: false };

    // 协调的 5 色矿物颜料，按方位角自然过渡
    const pigments = ['#1a56db', '#0e825a', '#c27210', '#d13d36', '#5b48c4'];

    const particles: OrbitalParticle[] = [];

    const buildOrbit = () => {
      particles.length = 0;
      const rings = 6;
      for (let ring = 0; ring < rings; ring++) {
        const count = 20 + ring * 11;
        const speed = (0.00042 + ring * 0.00008) * (ring % 2 === 0 ? 1 : -0.76);
        for (let i = 0; i < count; i++) {
          const baseAngle = (i / count) * Math.PI * 2 + ring * 0.38;
          const colorIdx = Math.floor(((baseAngle / (Math.PI * 2)) % 1) * pigments.length);
          particles.push({
            ring,
            baseAngle,
            speed,
            radialOffset: (Math.sin(i * 2.3 + ring) * 0.5 + 0.5) * 12 - 6,
            phase: i * 0.7 + ring * 1.1,
            length: 4.5 + (ring % 3) * 1.8,
            color: pigments[(colorIdx + pigments.length) % pigments.length],
            alpha: 0.34 + (ring / rings) * 0.34,
            dx: 0,
            dy: 0,
          });
        }
      }
    };

    const resize = () => {
      const parent = canvas.parentElement;
      if (!parent) return;
      const rect = parent.getBoundingClientRect();
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      width = Math.max(1, rect.width);
      height = Math.max(1, rect.height);
      canvas.width = Math.floor(width * dpr);
      canvas.height = Math.floor(height * dpr);
      canvas.style.width = `${width}px`;
      canvas.style.height = `${height}px`;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    const draw = () => {
      ctx.clearRect(0, 0, width, height);
      if (!reducedMotion) {
        time += 1;
      }

      // 轨道中心锚定在左侧展示区右下象限的开放空间
      const cx = width * 0.8;
      const cy = height * 0.58;
      const maxRadius = Math.min(width, height) * 0.56;

      for (const p of particles) {
        const angle = p.baseAngle + time * p.speed;
        const baseR = maxRadius * (0.22 + p.ring * 0.15) + p.radialOffset;
        const breathe = Math.sin(time * 0.012 + p.phase) * 4;
        const rx = (baseR + breathe) * 1.16;
        const ry = (baseR + breathe) * 0.86;

        const targetX = cx + Math.cos(angle) * rx;
        const targetY = cy + Math.sin(angle) * ry;

        if (!reducedMotion && pointer.active) {
          const distX = targetX + p.dx - pointer.x;
          const distY = targetY + p.dy - pointer.y;
          const distSq = distX * distX + distY * distY;
          const radius = 128;
          if (distSq > 1 && distSq < radius * radius) {
            const dist = Math.sqrt(distSq);
            const push = (1 - dist / radius) * 24;
            p.dx += ((distX / dist) * push - p.dx) * 0.14;
            p.dy += ((distY / dist) * push - p.dy) * 0.14;
          } else {
            p.dx *= 0.9;
            p.dy *= 0.9;
          }
        } else {
          p.dx *= 0.9;
          p.dy *= 0.9;
        }

        const px = targetX + p.dx;
        const py = targetY + p.dy;

        // 切线方向，令微粒呈自然流向
        const tangent = Math.atan2(Math.cos(angle) * 0.86, -Math.sin(angle) * 1.16);

        // 左半文字区域大幅柔化，右侧开放留白清晰显现
        const textMaskX = Math.max(0, Math.min(1, (px - width * 0.34) / (width * 0.28)));
        const textMaskY = Math.max(0, Math.min(1, (py - height * 0.12) / (height * 0.28)));
        const visibility = Math.max(textMaskX, textMaskY * 0.35);
        const alpha = p.alpha * (0.12 + 0.88 * visibility);

        ctx.save();
        ctx.translate(px, py);
        ctx.rotate(tangent);
        ctx.globalAlpha = alpha;
        ctx.strokeStyle = p.color;
        ctx.lineWidth = 1.85;
        ctx.lineCap = 'round';
        ctx.beginPath();
        ctx.moveTo(-p.length * 0.5, 0);
        ctx.lineTo(p.length * 0.5, 0);
        ctx.stroke();
        ctx.restore();
      }

      if (!reducedMotion) {
        rafId = window.requestAnimationFrame(draw);
      }
    };

    const onPointerMove = (e: PointerEvent) => {
      const rect = canvas.getBoundingClientRect();
      pointer.x = e.clientX - rect.left;
      pointer.y = e.clientY - rect.top;
      pointer.active =
        pointer.x >= 0 && pointer.x <= rect.width && pointer.y >= 0 && pointer.y <= rect.height;
    };

    const onPointerLeave = () => {
      pointer.active = false;
    };

    buildOrbit();
    resize();
    draw();

    window.addEventListener('resize', resize);
    window.addEventListener('pointermove', onPointerMove, { passive: true });
    window.addEventListener('pointerleave', onPointerLeave);

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener('resize', resize);
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('pointerleave', onPointerLeave);
    };
  }, []);

  return <canvas ref={canvasRef} className={`ag-particle-canvas ${className}`} aria-hidden="true" />;
};
