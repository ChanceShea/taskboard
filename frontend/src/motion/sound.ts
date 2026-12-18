let audioContext: AudioContext | null = null

/** A tiny, dependency-free paper-stamp chime played only when enabled. */
export function playCompletionSound(): void {
  try {
    const Ctor = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
    if (!Ctor) return
    audioContext ??= new Ctor()
    if (audioContext.state === 'suspended') void audioContext.resume()
    const now = audioContext.currentTime
    const notes = [
      { frequency: 587.33, start: 0, duration: 0.16, peak: 0.055 },
      { frequency: 880, start: 0.075, duration: 0.3, peak: 0.045 },
    ]
    for (const note of notes) {
      const oscillator = audioContext.createOscillator()
      const gain = audioContext.createGain()
      oscillator.type = 'sine'
      oscillator.frequency.setValueAtTime(note.frequency, now + note.start)
      gain.gain.setValueAtTime(0.0001, now + note.start)
      gain.gain.exponentialRampToValueAtTime(note.peak, now + note.start + 0.012)
      gain.gain.exponentialRampToValueAtTime(0.0001, now + note.start + note.duration)
      oscillator.connect(gain).connect(audioContext.destination)
      oscillator.start(now + note.start)
      oscillator.stop(now + note.start + note.duration + 0.02)
    }
  } catch {
    // Sound is an optional delight; never interrupt task state updates for it.
  }
}
