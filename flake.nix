{
  description = "Ambiente de desenvolvimento";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { nixpkgs, ... }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
    in
    {
      devShells.${system}.default = pkgs.mkShell {
        packages = [
          pkgs.go
          pkgs.git
          pkgs.sqlite
          pkgs.postgresql
          pkgs.cloudflared
          pkgs.tailscale
        ];

        shellHook = ''
          export CGO_ENABLED=0
          export GO111MODULE=on
          echo "Go dev shell ready (CGO_ENABLED=$CGO_ENABLED)"
        '';
      };
    };
}
