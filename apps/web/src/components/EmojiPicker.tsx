import { useEffect, useRef, useState } from 'react';

const EMOJI = ('📺 🎬 🎮 📚 📖 🌸 🗯️ 💥 🎲 ✨ 🌐 🗺️ 🏰 🏯 🏙️ 🌋 🌊 🌲 🏔️ 🏜️ 🌌 🌙 ☀️ ⭐ 🔥 ❄️ ⚡ 🌪️ 💧 🌿 ' +
  '⚔️ 🛡️ 🏹 🔮 🪄 💎 👑 💍 📜 🗝️ ⚗️ 🧪 🕯️ 🏮 ⚓ 🚀 🛸 🤖 👾 🧬 ' +
  '🐉 🦊 🐺 🦅 🐍 🕷️ 🦋 🐙 👻 💀 😈 👁️ 🧙 🧝 🧛 🧟 🦸 🦹 👤 👥 ❤️ 🖤 ☠️ ⚖️ 🎭 🎵 🏆 📌 🔖 🏷️').split(' ');

/** A button showing the current emoji; opens a grid to pick another (or clear it). */
export function EmojiPicker({ value, onChange, label, fallback = '＋', className = '' }: { value?: string; onChange: (v: string) => void; label: string; fallback?: string; className?: string }) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false); };
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('mousedown', close);
    document.addEventListener('keydown', esc);
    return () => { document.removeEventListener('mousedown', close); document.removeEventListener('keydown', esc); };
  }, [open]);
  return (
    <span className={`emoji-pick ${className}`} ref={box}>
      <button type="button" className="emoji-btn" aria-label={label} aria-expanded={open} title={label} onClick={() => setOpen(!open)}>{value || fallback}</button>
      {open && (
        <span className="emoji-pop" role="dialog" aria-label={label}>
          <span className="emoji-grid">
            {EMOJI.map((e) => <button type="button" key={e} onClick={() => { onChange(e); setOpen(false); }}>{e}</button>)}
          </span>
          <button type="button" className="btn ghost" onClick={() => { onChange(''); setOpen(false); }}>Remove</button>
        </span>
      )}
    </span>
  );
}
