export interface VaultEnvelope {
  kdf: string;
  iterations: number;
  salt: string;
  nonce: string;
  ciphertext: string;
}
export declare const MIN_PBKDF2_ITERATIONS: number;
export declare function encryptVault(passphrase: string, profile: unknown, iterations?: number): Promise<VaultEnvelope>;
export declare function decryptVault(passphrase: string, envelope: VaultEnvelope): Promise<unknown>;
