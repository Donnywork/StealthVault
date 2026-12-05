import { ExternalLinkIcon, InfoOutlineIcon } from "@chakra-ui/icons";
import { Image, Text, VStack } from "@chakra-ui/react";
import extensionPackage from "../../../package.json";
import {
  ListItem,
  ListItemContent,
  ListItemDescription,
  ListItemMedia,
  ListItemMeta,
  ListItemTitle,
  ListSurface,
  ScreenSection,
} from "@/components/ui";
import BrandWordmark from "@/components/BrandWordmark";
import {
  WALLETCHAN_EXTENSION_LICENSE_URL,
  STEALTHVAULT_SITE_URL,
  STEALTHVAULT_SOURCE_URL,
  WALLETCHAN_THIRD_PARTY_NOTICES_URL,
} from "@/constants/externalUrls";
import { SettingsScreenFrame } from "./SettingsScreenFrame";

interface AboutSettingsProps {
  themeName: string;
  onBack: () => void;
}

export default function AboutSettings({ themeName, onBack }: AboutSettingsProps) {
  const open = (url: string) => chrome.tabs.create({ url });

  return (
    <SettingsScreenFrame title="About" onBack={onBack}>
      <VStack align="stretch" spacing={5}>
        <VStack spacing={3} pt={6} pb={2}>
          <Image
            src="stealthvault-icon.png"
            alt="StealthVault Wallet"
            boxSize="64px"
            borderRadius="lg"
          />
          <VStack spacing={0.5}>
            <BrandWordmark as="h2" fontSize="2xl" />
            <Text color="fg.secondary" fontSize="sm">
              Version {extensionPackage.version} · Based on WalletChan
            </Text>
          </VStack>
        </VStack>

        <ScreenSection title="App information">
          <ListSurface>
            <ListItem>
              <ListItemMedia><InfoOutlineIcon aria-hidden="true" /></ListItemMedia>
              <ListItemContent>
                <ListItemTitle>Theme</ListItemTitle>
                <ListItemDescription>Current visual style</ListItemDescription>
              </ListItemContent>
              <ListItemMeta>{themeName}</ListItemMeta>
            </ListItem>
            <ListItem>
              <ListItemContent>
                <ListItemTitle>Security model</ListItemTitle>
                <ListItemDescription>
                  Private keys and recovery phrases are encrypted locally on this device.
                </ListItemDescription>
              </ListItemContent>
            </ListItem>
          </ListSurface>
        </ScreenSection>

        <ScreenSection title="Links">
          <ListSurface>
            <ListItem interactive onClick={() => open(STEALTHVAULT_SITE_URL)}>
              <ListItemContent>
                <ListItemTitle>StealthVault website</ListItemTitle>
                <ListItemDescription>Product information and support</ListItemDescription>
              </ListItemContent>
              <ListItemMeta><ExternalLinkIcon aria-hidden="true" /></ListItemMeta>
            </ListItem>
            <ListItem interactive onClick={() => open(STEALTHVAULT_SOURCE_URL)}>
              <ListItemContent>
                <ListItemTitle>Source code</ListItemTitle>
                <ListItemDescription>
                  StealthVault Wallet source on GitHub
                </ListItemDescription>
              </ListItemContent>
              <ListItemMeta><ExternalLinkIcon aria-hidden="true" /></ListItemMeta>
            </ListItem>
            <ListItem
              interactive
              onClick={() => open(WALLETCHAN_EXTENSION_LICENSE_URL)}
            >
              <ListItemContent>
                <ListItemTitle>Open-source license</ListItemTitle>
                <ListItemDescription>GNU GPL v3</ListItemDescription>
              </ListItemContent>
              <ListItemMeta><ExternalLinkIcon aria-hidden="true" /></ListItemMeta>
            </ListItem>
            <ListItem
              interactive
              onClick={() => open(WALLETCHAN_THIRD_PARTY_NOTICES_URL)}
            >
              <ListItemContent>
                <ListItemTitle>Third-party notices</ListItemTitle>
              </ListItemContent>
              <ListItemMeta><ExternalLinkIcon aria-hidden="true" /></ListItemMeta>
            </ListItem>
          </ListSurface>
        </ScreenSection>
      </VStack>
    </SettingsScreenFrame>
  );
}
