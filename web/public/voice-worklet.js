// AudioWorklet input runs on the browser's audio rendering thread. Batch
// mono frames into transferable buffers; never send audio to the server.
class GoChatVoiceCapture extends AudioWorkletProcessor {
  constructor() {
    super();
    this.buffer = new Float32Array(4096);
    this.used = 0;
    this.done = false;
    this.port.onmessage = ({ data }) => {
      if (data === "flush" && !this.done) {
        this.done = true;
        this.flush();
        this.port.postMessage("flushed");
      }
    };
  }
  flush() {
    if (!this.used) return;
    const out = this.buffer.slice(0, this.used);
    this.used = 0;
    this.port.postMessage(out, [out.buffer]);
  }
  process(inputs) {
    if (this.done) return true;
    const channels = inputs[0];
    if (!channels || !channels.length) return true;
    for (let i = 0; i < channels[0].length; i++) {
      let sample = 0;
      for (const channel of channels) sample += channel[i] || 0;
      this.buffer[this.used++] = sample / channels.length;
      if (this.used === this.buffer.length) this.flush();
    }
    return true;
  }
}
registerProcessor("gochat-voice-capture", GoChatVoiceCapture);
