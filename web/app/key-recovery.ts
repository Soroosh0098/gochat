"use client";

// Local-only encrypted device-key recovery. The format is deliberately fixed
// and versioned so untrusted files cannot select arbitrary crypto parameters.
// No recovery password or plaintext JWK is written to storage or the network.
const VERSION = 1;
const TYPE = "gochat-device-recovery";
const ITERATIONS = 600_000;
const MAX_FILE = 16 * 1024;
const MAX_CIPHERTEXT = 8 * 1024;
const te = new TextEncoder();
const td = new TextDecoder("utf-8", { fatal: true });

export type RecoveryScope = { origin: string; accountId: string };
export type RecoveryPrivateJWK = {
  kty: "EC";
  crv: "P-256";
  x: string;
  y: string;
  d: string;
};
export type RecoveryEnvelope = {
  type: typeof TYPE;
  version: typeof VERSION;
  kdf: "PBKDF2-SHA256";
  iterations: typeof ITERATIONS;
  cipher: "A256GCM";
  salt: string;
  iv: string;
  ciphertext: string;
};
export type RecoveredKeys = {
  deviceId: string;
  label: string;
  encryption: Omit<RecoveryPrivateJWK, "d">;
  signing: Omit<RecoveryPrivateJWK, "d">;
  encryptionPrivate: CryptoKey;
  signingPrivate: CryptoKey;
  envelope: RecoveryEnvelope;
};

function b64u(bytes: Uint8Array) {
  return btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/g, "");
}
function decode(s: unknown, min: number, max: number): Uint8Array<ArrayBuffer> {
  if (
    typeof s !== "string" ||
    s.length < Math.ceil((min * 8) / 6) ||
    s.length > Math.ceil((max * 8) / 6) ||
    !/^[A-Za-z0-9_-]+$/.test(s) ||
    s.length % 4 === 1
  )
    throw Error("recovery_invalid");
  const raw = atob(s.replace(/-/g, "+").replace(/_/g, "/"));
  const bytes = Uint8Array.from(raw, (c) => c.charCodeAt(0));
  if (bytes.length < min || bytes.length > max || b64u(bytes) !== s)
    throw Error("recovery_invalid");
  return bytes;
}
function exact(v: unknown, fields: string[]): v is Record<string, unknown> {
  if (typeof v !== "object" || !v || Array.isArray(v)) return false;
  const keys = Object.keys(v);
  return keys.length === fields.length && fields.every((k) => keys.includes(k));
}
function scopeOK(scope: RecoveryScope) {
  try {
    return (
      new URL(scope.origin).origin === scope.origin &&
      typeof scope.accountId === "string" &&
      /^[A-Za-z0-9_-]{1,128}$/.test(scope.accountId)
    );
  } catch {
    return false;
  }
}
function aad(scope: RecoveryScope) {
  if (!scopeOK(scope)) throw Error("recovery_invalid");
  // AAD binds the ciphertext to the exact web origin and logged-in account.
  return te.encode(
    JSON.stringify([TYPE, VERSION, scope.origin, scope.accountId]),
  );
}
export function strongRecoveryPassphrase(password: string) {
  const size = Array.from(password).length;
  return size >= 14 && size <= 256 && /\S/.test(password);
}
async function derive(
  password: string,
  salt: Uint8Array<ArrayBuffer>,
  usage: KeyUsage,
) {
  if (!strongRecoveryPassphrase(password)) throw Error("recovery_passphrase");
  if (!globalThis.crypto?.subtle) throw Error("crypto_unavailable");
  const secret = te.encode(password);
  try {
    const base = await crypto.subtle.importKey("raw", secret, "PBKDF2", false, [
      "deriveKey",
    ]);
    return await crypto.subtle.deriveKey(
      { name: "PBKDF2", hash: "SHA-256", salt, iterations: ITERATIONS },
      base,
      { name: "AES-GCM", length: 256 },
      false,
      [usage],
    );
  } finally {
    secret.fill(0);
  }
}

export function recoveryPrivateJWK(
  v: JsonWebKey | unknown,
): RecoveryPrivateJWK {
  // Exported keys may include ext/key_ops/alg; only canonical required fields
  // are copied into the encrypted payload. Imports are validated separately.
  if (!v || typeof v !== "object") throw Error("recovery_invalid");
  const x = v as Record<string, unknown>;
  if (x.kty !== "EC" || x.crv !== "P-256") throw Error("recovery_invalid");
  decode(x.x, 32, 32);
  decode(x.y, 32, 32);
  decode(x.d, 32, 32);
  return {
    kty: "EC",
    crv: "P-256",
    x: x.x as string,
    y: x.y as string,
    d: x.d as string,
  };
}
function publicOf(v: RecoveryPrivateJWK) {
  return { kty: v.kty, crv: v.crv, x: v.x, y: v.y } as const;
}
function validLabel(v: unknown) {
  return (
    typeof v === "string" &&
    Array.from(v).length >= 1 &&
    Array.from(v).length <= 60 &&
    !/^[\s]*$/.test(v) &&
    !/[\x00-\x1f\x7f]/.test(v)
  );
}
function validDeviceId(v: unknown) {
  return typeof v === "string" && /^[A-Za-z0-9_-]{16,80}$/.test(v);
}
export async function sealRecovery(
  scope: RecoveryScope,
  deviceId: string,
  label: string,
  encryption: RecoveryPrivateJWK,
  signing: RecoveryPrivateJWK,
  password: string,
): Promise<RecoveryEnvelope> {
  if (!scopeOK(scope) || !validLabel(label) || !validDeviceId(deviceId))
    throw Error("recovery_invalid");
  if (!strongRecoveryPassphrase(password)) throw Error("recovery_passphrase");
  const enc = recoveryPrivateJWK(encryption),
    sig = recoveryPrivateJWK(signing);
  if (enc.x === sig.x && enc.y === sig.y) throw Error("recovery_invalid");
  const salt = crypto.getRandomValues(new Uint8Array(32)),
    iv = crypto.getRandomValues(new Uint8Array(12));
  const key = await derive(password, salt, "encrypt");
  const clear = te.encode(
    JSON.stringify({
      type: TYPE,
      version: VERSION,
      origin: scope.origin,
      accountId: scope.accountId,
      deviceId,
      label,
      encryption: enc,
      signing: sig,
    }),
  );
  try {
    const bytes = await crypto.subtle.encrypt(
      { name: "AES-GCM", iv, additionalData: aad(scope), tagLength: 128 },
      key,
      clear,
    );
    return {
      type: TYPE,
      version: VERSION,
      kdf: "PBKDF2-SHA256",
      iterations: ITERATIONS,
      cipher: "A256GCM",
      salt: b64u(salt),
      iv: b64u(iv),
      ciphertext: b64u(new Uint8Array(bytes)),
    };
  } finally {
    clear.fill(0);
  }
}

// Strict limits and exact parameter values are checked before the expensive
// KDF. Password, initialization vector, and ciphertext are never logged.
function parseEnvelope(text: string) {
  if (text.length < 1 || text.length > MAX_FILE)
    throw Error("recovery_invalid");
  let obj: unknown;
  try {
    obj = JSON.parse(text);
  } catch {
    throw Error("recovery_invalid");
  }
  if (
    !exact(obj, [
      "type",
      "version",
      "kdf",
      "iterations",
      "cipher",
      "salt",
      "iv",
      "ciphertext",
    ]) ||
    obj.type !== TYPE ||
    obj.version !== VERSION ||
    obj.kdf !== "PBKDF2-SHA256" ||
    obj.iterations !== ITERATIONS ||
    obj.cipher !== "A256GCM"
  )
    throw Error("recovery_invalid");
  const salt = decode(obj.salt, 32, 32),
    iv = decode(obj.iv, 12, 12),
    ciphertext = decode(obj.ciphertext, 17, MAX_CIPHERTEXT);
  return { envelope: obj as RecoveryEnvelope, salt, iv, ciphertext };
}

// Import private keys as non-extractable. Verify both private/public pairs
// cryptographically rather than merely trusting matching JWK coordinates:
export async function importRecoveryPairs(
  encryption: RecoveryPrivateJWK,
  signing: RecoveryPrivateJWK,
) {
  const enc = recoveryPrivateJWK(encryption),
    sig = recoveryPrivateJWK(signing);
  if (enc.x === sig.x && enc.y === sig.y) throw Error("recovery_invalid");
  const encryptionPublic = publicOf(enc),
    signingPublic = publicOf(sig);
  const [encryptionPrivate, signingPrivate, ep, sp] = await Promise.all([
    crypto.subtle.importKey(
      "jwk",
      enc,
      { name: "ECDH", namedCurve: "P-256" },
      false,
      ["deriveBits"],
    ),
    crypto.subtle.importKey(
      "jwk",
      sig,
      { name: "ECDSA", namedCurve: "P-256" },
      false,
      ["sign"],
    ),
    crypto.subtle.importKey(
      "jwk",
      encryptionPublic,
      { name: "ECDH", namedCurve: "P-256" },
      false,
      [],
    ),
    crypto.subtle.importKey(
      "jwk",
      signingPublic,
      { name: "ECDSA", namedCurve: "P-256" },
      false,
      ["verify"],
    ),
  ]);
  if (encryptionPrivate.extractable || signingPrivate.extractable)
    throw Error("recovery_invalid");
  const probe = crypto.getRandomValues(new Uint8Array(32));
  const signature = await crypto.subtle.sign(
    { name: "ECDSA", hash: "SHA-256" },
    signingPrivate,
    probe,
  );
  if (
    !(await crypto.subtle.verify(
      { name: "ECDSA", hash: "SHA-256" },
      sp,
      signature,
      probe,
    ))
  )
    throw Error("recovery_invalid");
  const ephemeral = await crypto.subtle.generateKey(
    { name: "ECDH", namedCurve: "P-256" },
    false,
    ["deriveBits"],
  );
  const a = new Uint8Array(
    await crypto.subtle.deriveBits(
      { name: "ECDH", public: ephemeral.publicKey },
      encryptionPrivate,
      256,
    ),
  );
  const b = new Uint8Array(
    await crypto.subtle.deriveBits(
      { name: "ECDH", public: ep },
      ephemeral.privateKey,
      256,
    ),
  );
  let diff = 0;
  for (let i = 0; i < 32; i++) diff |= a[i] ^ b[i];
  a.fill(0);
  b.fill(0);
  if (diff !== 0) throw Error("recovery_invalid");
  return {
    encryption: encryptionPublic,
    signing: signingPublic,
    encryptionPrivate,
    signingPrivate,
  };
}
export async function openRecovery(
  file: File,
  password: string,
  scope: RecoveryScope,
): Promise<RecoveredKeys> {
  if (!scopeOK(scope) || !file.size || file.size > MAX_FILE)
    throw Error("recovery_invalid");
  const { envelope, salt, iv, ciphertext } = parseEnvelope(await file.text());
  const key = await derive(password, salt, "decrypt");
  let clear: Uint8Array<ArrayBuffer>;
  try {
    clear = new Uint8Array(
      await crypto.subtle.decrypt(
        { name: "AES-GCM", iv, additionalData: aad(scope), tagLength: 128 },
        key,
        ciphertext,
      ),
    );
  } catch {
    throw Error("recovery_unlock_failed");
  }
  try {
    const data: unknown = JSON.parse(td.decode(clear));
    if (
      !exact(data, [
        "type",
        "version",
        "origin",
        "accountId",
        "deviceId",
        "label",
        "encryption",
        "signing",
      ]) ||
      data.type !== TYPE ||
      data.version !== VERSION ||
      data.origin !== scope.origin ||
      data.accountId !== scope.accountId ||
      !validLabel(data.label) ||
      !validDeviceId(data.deviceId) ||
      !exact(data.encryption, ["kty", "crv", "x", "y", "d"]) ||
      !exact(data.signing, ["kty", "crv", "x", "y", "d"])
    )
      throw Error("recovery_invalid");
    const keys = await importRecoveryPairs(
      recoveryPrivateJWK(data.encryption),
      recoveryPrivateJWK(data.signing),
    );
    return {
      deviceId: data.deviceId as string,
      label: data.label as string,
      ...keys,
      envelope,
    };
  } catch {
    throw Error("recovery_invalid");
  } finally {
    clear.fill(0);
  }
}

export function downloadRecovery(envelope: RecoveryEnvelope, id: string) {
  // The downloaded artifact contains only authenticated ciphertext and
  // required public KDF parameters. Never serialize the LocalDevice object.
  const text = JSON.stringify(envelope);
  parseEnvelope(text);
  const blob = new Blob([text + "\n"], { type: "application/json" });
  const url = URL.createObjectURL(blob),
    a = document.createElement("a");
  a.href = url;
  a.download = "gochat-device-recovery-" + id.slice(0, 12) + ".json";
  a.hidden = true;
  document.body.appendChild(a);
  a.click();
  a.remove();
  // Safari starts downloads asynchronously.
  setTimeout(() => URL.revokeObjectURL(url), 30_000);
}
