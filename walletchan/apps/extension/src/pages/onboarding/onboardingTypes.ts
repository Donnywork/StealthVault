export type OnboardingStep =
  | "welcome"
  | "ethereumRpc"
  | "accountType"
  | "bankrSetup"
  | "privateKey"
  | "seedPhrase"
  | "localVault"
  | "viewOnly"
  | "safeBunker"
  | "safe"
  | "ledger"
  | "trezor"
  | "bunkerDiscovery"
  | "password"
  | "success";

export type AccountTypeChoice =
  | "seedPhrase"
  | "privateKey"
  | "localVault"
  | "viewOnly"
  | "safeBunker"
  | "safe"
  | "ledger"
  | "trezor"
  | "bankr";

export type OnboardingErrors = {
  apiKey?: string;
  privateKey?: string;
  walletAddress?: string;
  viewOnlyAddress?: string;
  password?: string;
  confirmPassword?: string;
};

export const ACCOUNT_SETUP_STEPS = {
  bankr: "bankrSetup", privateKey: "privateKey", seedPhrase: "seedPhrase",
  localVault: "localVault", viewOnly: "viewOnly", ledger: "ledger", trezor: "trezor", safe: "safe", safeBunker: "safeBunker",
} as const satisfies Record<AccountTypeChoice, OnboardingStep>;

export const BUNKER_ONBOARDING_STEPS = [
  { title: "Choose account" }, { title: "Add details" }, { title: "Secure wallet" }, { title: "Import Bunkers" },
];
