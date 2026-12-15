module.exports = {
  root: true,
  env: { browser: true, es2020: true },
  globals: {
    AddEventListenerOptions: "readonly",
    BlobPart: "readonly",
    BodyInit: "readonly",
    BufferSource: "readonly",
    HeadersInit: "readonly",
    JSX: "readonly",
    React: "readonly",
    RequestCache: "readonly",
    RequestInfo: "readonly",
    RequestInit: "readonly",
    ScrollLogicalPosition: "readonly",
    __dirname: "readonly",
    chrome: "readonly",
    process: "readonly",
  },
  overrides: [
    {
      files: ["tests/**/*.ts", "tests/**/*.tsx", "scripts/**/*.ts"],
      env: { node: true },
    },
    {
      // Upstream keeps these arguments for caller compatibility and strips
      // the stored version before exporting signature history.
      files: [
        "src/components/FromAccountDisplay.tsx",
        "src/hooks/useAccountIdentityLabels.ts",
        "src/hooks/useAddressContactIdentities.ts",
        "src/lib/browserFavicon.ts",
        "src/chrome/signatureHistory/export.ts",
        "tests/dapp/connectionFavicon.test.ts",
      ],
      rules: {
        "@typescript-eslint/no-unused-vars": ["error", {
          argsIgnorePattern: "^_(chainId|size|id)$",
          varsIgnorePattern: "^_(chainId|version)$",
        }],
      },
    },
    {
      // This provider installer is plain inpage JavaScript, despite its use prefix.
      files: ["src/chrome/provider/inpage/bootstrap.ts", "tests/provider/sameOriginFrame.test.ts"],
      rules: { "react-hooks/rules-of-hooks": "off" },
    },
    {
      // The text decoder intentionally rejects non-printable control bytes.
      files: ["src/lib/decoder/attachedData.ts"],
      rules: { "no-control-regex": "off" },
    },
  ],
  extends: [
    "eslint:recommended",
    "plugin:@typescript-eslint/recommended",
    "plugin:react-hooks/recommended",
  ],
  ignorePatterns: ["dist", ".eslintrc.cjs"],
  parser: "@typescript-eslint/parser",
  plugins: ["react-refresh"],
  rules: {
    "react-refresh/only-export-components": [
      "warn",
      { allowConstantExport: true },
    ],
    "prefer-const": "off",
    "@typescript-eslint/ban-ts-comment": "off",
    "@typescript-eslint/no-explicit-any": "off",
    "no-undef": "error",
  },
};
