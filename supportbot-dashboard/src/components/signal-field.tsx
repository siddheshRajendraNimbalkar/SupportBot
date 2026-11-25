"use client";

import { useEffect, useRef } from "react";

interface Chunk {
  x: number;
  y: number;
  vx: number;
  vy: number;
  w: number;
  h: number;
}

/**
 * A field of drifting "text chunks". A query point (the pointer, or an autopilot
 * path when idle) retrieves the nearest chunks: they light up and connect to it.
 * That is what the bot does with your documents, drawn as a canvas.
 */
export function SignalField() {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    const ctx = canvas?.getContext("2d");
    if (!canvas || !ctx) return;

    const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let width = 0;
    let height = 0;
    let raf = 0;
    let chunks: Chunk[] = [];
    const query = { x: 0, y: 0, tx: 0, ty: 0, hasPointer: false, lastMove: 0 };

    const seed = () => {
      const count = Math.max(60, Math.min(190, Math.round((width * height) / 9000)));
      chunks = Array.from({ length: count }, () => ({
        x: Math.random() * width,
        y: Math.random() * height,
        vx: (Math.random() - 0.5) * 0.22,
        vy: (Math.random() - 0.5) * 0.22,
        w: 8 + Math.random() * 20,
        h: 3 + Math.random() * 2,
      }));
    };

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      width = rect.width;
      height = rect.height;
      canvas.width = Math.round(width * dpr);
      canvas.height = Math.round(height * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      seed();
      if (query.x === 0 && query.y === 0) {
        query.x = query.tx = width * 0.6;
        query.y = query.ty = height * 0.5;
      }
      if (reduceMotion) draw(0);
    };

    const roundRect = (x: number, y: number, w: number, h: number) => {
      const r = h / 2;
      ctx.beginPath();
      ctx.moveTo(x + r, y);
      ctx.arcTo(x + w, y, x + w, y + h, r);
      ctx.arcTo(x + w, y + h, x, y + h, r);
      ctx.arcTo(x, y + h, x, y, r);
      ctx.arcTo(x, y, x + w, y, r);
      ctx.closePath();
    };

    const draw = (time: number) => {
      ctx.clearRect(0, 0, width, height);

      const idle = !query.hasPointer || time - query.lastMove > 2500;
      if (idle) {
        query.tx = width * (0.55 + 0.26 * Math.sin(time * 0.00032));
        query.ty = height * (0.5 + 0.27 * Math.sin(time * 0.00043 + 1.3));
      }
      query.x += (query.tx - query.x) * 0.08;
      query.y += (query.ty - query.y) * 0.08;

      const radius = Math.min(240, Math.max(150, width * 0.26));
      const hits: { c: Chunk; strength: number }[] = [];

      for (const c of chunks) {
        if (!reduceMotion) {
          c.x += c.vx;
          c.y += c.vy;
          if (c.x < -30) c.x = width + 30;
          if (c.x > width + 30) c.x = -30;
          if (c.y < -10) c.y = height + 10;
          if (c.y > height + 10) c.y = -10;
        }
        const dx = c.x - query.x;
        const dy = c.y - query.y;
        const d = Math.hypot(dx, dy);
        const strength = d < radius ? 1 - d / radius : 0;
        if (strength > 0) hits.push({ c, strength });

        ctx.fillStyle = strength > 0
          ? `rgba(134,242,197,${0.35 + strength * 0.65})`
          : "rgba(255,255,255,0.26)";
        roundRect(c.x, c.y, c.w * (1 + strength * 0.8), c.h);
        ctx.fill();
      }

      hits.sort((a, b) => b.strength - a.strength);
      ctx.lineWidth = 1;
      for (const { c, strength } of hits.slice(0, 8)) {
        ctx.strokeStyle = `rgba(134,242,197,${strength * 0.55})`;
        ctx.beginPath();
        ctx.moveTo(query.x, query.y);
        ctx.lineTo(c.x + c.w / 2, c.y + c.h / 2);
        ctx.stroke();
      }

      const glow = ctx.createRadialGradient(query.x, query.y, 0, query.x, query.y, radius);
      glow.addColorStop(0, "rgba(134,242,197,0.22)");
      glow.addColorStop(1, "rgba(134,242,197,0)");
      ctx.fillStyle = glow;
      ctx.beginPath();
      ctx.arc(query.x, query.y, radius, 0, Math.PI * 2);
      ctx.fill();

      ctx.strokeStyle = "rgba(255,255,255,0.9)";
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.arc(query.x, query.y, 11, 0, Math.PI * 2);
      ctx.stroke();
      ctx.fillStyle = "#86f2c5";
      ctx.beginPath();
      ctx.arc(query.x, query.y, 4, 0, Math.PI * 2);
      ctx.fill();
    };

    const loop = (time: number) => {
      draw(time);
      raf = requestAnimationFrame(loop);
    };

    const onMove = (event: PointerEvent) => {
      const rect = canvas.getBoundingClientRect();
      const x = event.clientX - rect.left;
      const y = event.clientY - rect.top;
      if (x < 0 || y < 0 || x > rect.width || y > rect.height) return;
      query.tx = x;
      query.ty = y;
      query.hasPointer = true;
      query.lastMove = performance.now();
    };

    const onVisibility = () => {
      cancelAnimationFrame(raf);
      if (!document.hidden && !reduceMotion) raf = requestAnimationFrame(loop);
    };

    const observer = new ResizeObserver(resize);
    observer.observe(canvas);
    resize();
    if (!reduceMotion) {
      raf = requestAnimationFrame(loop);
      window.addEventListener("pointermove", onMove);
      document.addEventListener("visibilitychange", onVisibility);
    }
    return () => {
      cancelAnimationFrame(raf);
      observer.disconnect();
      window.removeEventListener("pointermove", onMove);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, []);

  return <canvas ref={ref} aria-hidden="true" />;
}
