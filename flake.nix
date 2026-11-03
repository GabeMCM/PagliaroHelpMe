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
          pkgs.nodejs_22
          pkgs.cacert
          pkgs.git
          pkgs.sqlite
          pkgs.postgresql
          pkgs.cloudflared
          pkgs.tailscale
        ];

        shellHook = ''
          export CGO_ENABLED=0
          export GO111MODULE=on
          export NODE_EXTRA_CA_CERTS="${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt"
          echo "Go + Node dev shell ready (CGO_ENABLED=$CGO_ENABLED)"
        '';
      };
    };
}
