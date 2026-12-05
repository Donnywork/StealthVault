import { Text, type TextProps } from "@chakra-ui/react";

type BrandWordmarkProps = Omit<TextProps, "children">;

export default function BrandWordmark(props: BrandWordmarkProps) {
  return (
    <Text
      as="span"
      fontFamily="brand"
      fontSize="xl"
      fontWeight="400"
      lineHeight="1"
      letterSpacing="0.025em"
      whiteSpace="nowrap"
      {...props}
    >
      StealthVault Wallet
    </Text>
  );
}
