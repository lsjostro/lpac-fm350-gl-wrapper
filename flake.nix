{
  description = "fm350-gl lpac wrapper";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      self,
      nixpkgs,
      utils,
    }:
    utils.lib.eachDefaultSystem (
      system:
      let
        inherit (nixpkgs) lib;

        pkgs = import nixpkgs {
          inherit system;
        };
        devPkgs = with pkgs; [
          golangci-lint
          delve
          git
          go_1_24
          gopls
          go-task
          golines
          goreleaser
          gotestsum
        ];
      in
      {
        devShells = {
          default = pkgs.mkShell {
            packages = devPkgs;
          };
        };
      }
    );
}
