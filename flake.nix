{
  description = "hr: feeds and syncs into a notes vault";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";

  outputs = { self, nixpkgs }:
    let
      systems = [ "aarch64-darwin" "aarch64-linux" "x86_64-linux" ];
      forAll = f: nixpkgs.lib.genAttrs systems
        (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (pkgs: {
        default = pkgs.buildGoModule {
          pname = "hr";
          version = self.shortRev or self.dirtyShortRev or "dev";
          src = ./.;
          # The hash of go.sum's modules: update it when go.sum changes
          # (nix build prints the new value on a mismatch).
          vendorHash = "sha256-VX6zxPAt1MYb1YECZZDtCBdMqDmk35yEX8bODqSWrwo=";
        };
      });

      devShells = forAll (pkgs: {
        default = pkgs.mkShell {
          inputsFrom =
            [ self.packages.${pkgs.stdenv.hostPlatform.system}.default ];
          packages = with pkgs; [ gopls ];
        };
      });
    };
}
