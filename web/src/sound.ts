// Zero-dependency Web Audio synthesizer for chill ambient duel BGM & crisp duel SFX.
// Works offline in PWA, MacBook & Galaxy S26 Ultra with zero copyrighted audio assets.

class DuelAudioEngine {
  private ctx: AudioContext | null = null;
  private sfxEnabled = true;
  private musicEnabled = false;
  private musicTimer: number | null = null;
  private step = 0;

  private ensureCtx(): AudioContext | null {
    if (typeof window === 'undefined') return null;
    if (!this.ctx) {
      const AC = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
      if (!AC) return null;
      this.ctx = new AC();
    }
    if (this.ctx.state === 'suspended') {
      this.ctx.resume().catch(() => {});
    }
    return this.ctx;
  }

  public setSfxEnabled(v: boolean) {
    this.sfxEnabled = v;
  }

  public isSfxEnabled() {
    return this.sfxEnabled;
  }

  public isMusicEnabled() {
    return this.musicEnabled;
  }

  public setMusicEnabled(v: boolean) {
    this.musicEnabled = v;
    if (v) {
      this.startMusic();
    } else {
      this.stopMusic();
    }
  }

  // Chill mystic lo-fi duel progression (Dm9 -> Bbmaj7 -> Gm9 -> Asus4) at relaxed ~74 BPM
  private startMusic() {
    if (this.musicTimer !== null) return;
    const ctx = this.ensureCtx();
    if (!ctx) return;

    const chords: number[][] = [
      [146.83, 220.0, 261.63, 329.63, 349.23], // Dm9
      [116.54, 174.61, 220.0, 293.66, 349.23], // Bbmaj7
      [196.0, 233.08, 293.66, 349.23, 440.0],  // Gm9
      [110.0, 164.81, 220.0, 293.66, 329.63],  // Asus4
    ];
    const arpNotes = [
      587.33, 659.25, 523.25, 440.0,
      587.33, 523.25, 440.0, 349.23,
      466.16, 523.25, 587.33, 440.0,
      440.0, 392.0, 329.63, 440.0,
    ];

    const playTick = () => {
      if (!this.musicEnabled) return;
      const ac = this.ensureCtx();
      if (!ac || ac.state !== 'running') return;
      const now = ac.currentTime;

      // Soft warm pad chord every 4 steps
      if (this.step % 4 === 0) {
        const chord = chords[Math.floor(this.step / 4) % chords.length];
        chord.forEach((freq, idx) => {
          const osc = ac.createOscillator();
          const filt = ac.createBiquadFilter();
          const gain = ac.createGain();
          osc.type = idx === 0 ? 'triangle' : 'sine';
          osc.frequency.setValueAtTime(freq, now);
          filt.type = 'lowpass';
          filt.frequency.setValueAtTime(700, now);

          const vol = idx === 0 ? 0.045 : 0.022;
          gain.gain.setValueAtTime(0.0001, now);
          gain.gain.linearRampToValueAtTime(vol, now + 0.55);
          gain.gain.exponentialRampToValueAtTime(0.0008, now + 3.4);

          osc.connect(filt);
          filt.connect(gain);
          gain.connect(ac.destination);
          osc.start(now);
          osc.stop(now + 3.5);
        });
      }

      // Gentle pentatonic Rhodes/bell pluck on off-beats
      if (this.step % 2 === 0 || this.step % 4 === 3) {
        const freq = arpNotes[this.step % arpNotes.length];
        const osc = ac.createOscillator();
        const gain = ac.createGain();
        osc.type = 'triangle';
        osc.frequency.setValueAtTime(freq, now);
        gain.gain.setValueAtTime(0.0001, now);
        gain.gain.linearRampToValueAtTime(0.022, now + 0.03);
        gain.gain.exponentialRampToValueAtTime(0.0005, now + 1.1);
        osc.connect(gain);
        gain.connect(ac.destination);
        osc.start(now);
        osc.stop(now + 1.15);
      }

      this.step = (this.step + 1) % 16;
    };

    playTick();
    this.musicTimer = window.setInterval(playTick, 810);
  }

  private stopMusic() {
    if (this.musicTimer !== null) {
      clearInterval(this.musicTimer);
      this.musicTimer = null;
    }
  }

  // ---------------- Duel Sound Effects ----------------

  public playDraw() {
    if (!this.sfxEnabled) return;
    const ac = this.ensureCtx();
    if (!ac) return;
    const now = ac.currentTime;
    // Crisp filtered noise swish
    const len = Math.floor(ac.sampleRate * 0.09);
    const buf = ac.createBuffer(1, len, ac.sampleRate);
    const ch = buf.getChannelData(0);
    for (let i = 0; i < len; i++) ch[i] = (Math.random() * 2 - 1) * (1 - i / len);
    const src = ac.createBufferSource();
    src.buffer = buf;
    const filt = ac.createBiquadFilter();
    filt.type = 'bandpass';
    filt.frequency.setValueAtTime(2200, now);
    filt.frequency.exponentialRampToValueAtTime(4200, now + 0.08);
    const gain = ac.createGain();
    gain.gain.setValueAtTime(0.11, now);
    gain.gain.exponentialRampToValueAtTime(0.001, now + 0.09);
    src.connect(filt);
    filt.connect(gain);
    gain.connect(ac.destination);
    src.start(now);
  }

  public playSummon(special = false) {
    if (!this.sfxEnabled) return;
    const ac = this.ensureCtx();
    if (!ac) return;
    const now = ac.currentTime;
    const notes = special ? [293.66, 440.0, 587.33, 880.0] : [329.63, 493.88, 659.25];
    notes.forEach((freq, i) => {
      const osc = ac.createOscillator();
      const gain = ac.createGain();
      osc.type = special ? 'triangle' : 'sine';
      osc.frequency.setValueAtTime(freq, now + i * 0.045);
      gain.gain.setValueAtTime(0.0001, now + i * 0.045);
      gain.gain.linearRampToValueAtTime(special ? 0.09 : 0.07, now + i * 0.045 + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.001, now + i * 0.045 + (special ? 0.45 : 0.28));
      osc.connect(gain);
      gain.connect(ac.destination);
      osc.start(now + i * 0.045);
      osc.stop(now + i * 0.045 + 0.5);
    });
  }

  public playChain(linkNo = 1) {
    if (!this.sfxEnabled) return;
    const ac = this.ensureCtx();
    if (!ac) return;
    const now = ac.currentTime;
    const base = 520 + Math.min(linkNo, 6) * 110;
    const osc = ac.createOscillator();
    const gain = ac.createGain();
    osc.type = 'sine';
    osc.frequency.setValueAtTime(base, now);
    osc.frequency.exponentialRampToValueAtTime(base * 1.45, now + 0.14);
    gain.gain.setValueAtTime(0.09, now);
    gain.gain.exponentialRampToValueAtTime(0.001, now + 0.22);
    osc.connect(gain);
    gain.connect(ac.destination);
    osc.start(now);
    osc.stop(now + 0.24);
  }

  public playAttack() {
    if (!this.sfxEnabled) return;
    const ac = this.ensureCtx();
    if (!ac) return;
    const now = ac.currentTime;
    // Kinetic sword-slash sweep + metallic ping
    const osc = ac.createOscillator();
    const gain = ac.createGain();
    osc.type = 'sawtooth';
    osc.frequency.setValueAtTime(620, now);
    osc.frequency.exponentialRampToValueAtTime(110, now + 0.18);
    const filt = ac.createBiquadFilter();
    filt.type = 'lowpass';
    filt.frequency.setValueAtTime(1800, now);
    gain.gain.setValueAtTime(0.12, now);
    gain.gain.exponentialRampToValueAtTime(0.001, now + 0.2);
    osc.connect(filt);
    filt.connect(gain);
    gain.connect(ac.destination);
    osc.start(now);
    osc.stop(now + 0.22);
  }

  public playDamage() {
    if (!this.sfxEnabled) return;
    const ac = this.ensureCtx();
    if (!ac) return;
    const now = ac.currentTime;
    // Punchy low impact + retro LP counter drop ticks
    const sub = ac.createOscillator();
    const subGain = ac.createGain();
    sub.type = 'triangle';
    sub.frequency.setValueAtTime(140, now);
    sub.frequency.exponentialRampToValueAtTime(38, now + 0.24);
    subGain.gain.setValueAtTime(0.22, now);
    subGain.gain.exponentialRampToValueAtTime(0.001, now + 0.26);
    sub.connect(subGain);
    subGain.connect(ac.destination);
    sub.start(now);
    sub.stop(now + 0.28);

    for (let i = 0; i < 4; i++) {
      const tick = ac.createOscillator();
      const tg = ac.createGain();
      tick.type = 'square';
      tick.frequency.setValueAtTime(880 - i * 95, now + 0.06 + i * 0.045);
      tg.gain.setValueAtTime(0.035, now + 0.06 + i * 0.045);
      tg.gain.exponentialRampToValueAtTime(0.001, now + 0.095 + i * 0.045);
      tick.connect(tg);
      tg.connect(ac.destination);
      tick.start(now + 0.06 + i * 0.045);
      tick.stop(now + 0.1 + i * 0.045);
    }
  }

  public playWin(victory: boolean) {
    if (!this.sfxEnabled) return;
    const ac = this.ensureCtx();
    if (!ac) return;
    const now = ac.currentTime;
    const seq = victory ? [523.25, 659.25, 783.99, 1046.5] : [392.0, 349.23, 311.13, 261.63];
    seq.forEach((f, i) => {
      const osc = ac.createOscillator();
      const g = ac.createGain();
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(f, now + i * 0.12);
      g.gain.setValueAtTime(0.0001, now + i * 0.12);
      g.gain.linearRampToValueAtTime(0.11, now + i * 0.12 + 0.02);
      g.gain.exponentialRampToValueAtTime(0.001, now + i * 0.12 + 0.5);
      osc.connect(g);
      g.connect(ac.destination);
      osc.start(now + i * 0.12);
      osc.stop(now + i * 0.12 + 0.55);
    });
  }
}

export const duelAudio = new DuelAudioEngine();
