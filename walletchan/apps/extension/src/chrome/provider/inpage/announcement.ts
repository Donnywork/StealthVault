import { WALLET_ICON } from "../../walletIcon";
import type { ImpersonatorProvider } from "./provider";
import { getProviderInstance } from "./providerRegistry";

type WindowWithEthereum = Window & { ethereum?: unknown };

export const PROVIDER_RDNS = "io.github.donnywork.stealthvault";

const providerInfo = {
  uuid: crypto.randomUUID(),
  name: "StealthVault Wallet",
  icon: WALLET_ICON,
  rdns: PROVIDER_RDNS,
};

export function announceProvider(): void {
  const provider = getProviderInstance();
  if (!provider) return;
  const detail = Object.freeze({
    info: Object.freeze({ ...providerInfo }),
    provider,
  });
  window.dispatchEvent(
    new CustomEvent("eip6963:announceProvider", { detail }),
  );
}

/** Preserve legacy window.ethereum discovery without weakening EIP-6963. */
export function setWindowEthereum(provider: ImpersonatorProvider): boolean {
  try {
    try {
      delete (window as WindowWithEthereum).ethereum;
    } catch {
      // Existing property may be non-configurable.
    }
    try {
      (window as WindowWithEthereum).ethereum = provider;
      if ((window as WindowWithEthereum).ethereum === provider) return true;
    } catch {
      // Fall through to an explicit descriptor.
    }
    Object.defineProperty(window, "ethereum", {
      value: provider,
      writable: true,
      configurable: true,
      enumerable: true,
    });
    return (window as WindowWithEthereum).ethereum === provider;
  } catch {
    console.warn(
      "StealthVault Wallet: Could not set window.ethereum (another wallet may have claimed it).",
      "Dapps supporting EIP-6963 will still be able to discover StealthVault Wallet.",
    );
    return false;
  }
}

export function installProviderAnnouncementListener(): void {
  window.addEventListener("eip6963:requestProvider", announceProvider);
}
