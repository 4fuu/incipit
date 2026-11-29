{
  description = "Incipit - a writing workspace built with Go and MyGo";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    gomod2nix = {
      url = "github:nix-community/gomod2nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    { self
    , nixpkgs
    , gomod2nix
    ,
    }:
    let
      linuxSystems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      devSystems = linuxSystems ++ [
        "aarch64-darwin"
      ];
      forLinuxSystems = nixpkgs.lib.genAttrs linuxSystems;
      forDevSystems = nixpkgs.lib.genAttrs devSystems;
      mkPackage =
        pkgs:
        let
          inherit
            (pkgs.callPackage "${gomod2nix}/builder" {
              gomod2nix = gomod2nix.packages.${pkgs.stdenv.hostPlatform.system}.default;
            })
            buildGoApplication
            ;
        in
        import ./nix/package.nix { inherit pkgs buildGoApplication; };
    in
    {
      packages = forLinuxSystems (
        system:
        let
          incipit = mkPackage nixpkgs.legacyPackages.${system};
        in
        {
          inherit incipit;
          default = incipit;
        }
      );

      apps = forLinuxSystems (
        system:
        let
          app = {
            type = "app";
            program = nixpkgs.lib.getExe self.packages.${system}.default;
            meta.description = self.packages.${system}.default.meta.description;
          };
        in
        {
          incipit = app;
          default = app;
        }
      );

      checks = forLinuxSystems (system: {
        package = self.packages.${system}.default;
      });

      devShells = forDevSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          desktopLibraries = pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux (
            import ./nix/desktop-libraries.nix { inherit pkgs; }
          );
        in
        {
          default = pkgs.mkShell {
            packages = with pkgs; [
              go_1_27
              gotools
              golangci-lint
              gopls
              nixpkgs-fmt
              jq
              gomod2nix.packages.${system}.default
            ];

            GOTOOLCHAIN = "go1.27.3+auto";
            CGO_ENABLED = "0";

            shellHook = pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux ''
              export LD_LIBRARY_PATH="/run/opengl-driver/lib:${pkgs.lib.makeLibraryPath desktopLibraries}''${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
              export XDG_DATA_DIRS="${pkgs.gsettings-desktop-schemas}/share/gsettings-schemas/${pkgs.gsettings-desktop-schemas.name}:${pkgs.gtk3}/share/gsettings-schemas/${pkgs.gtk3.name}:${pkgs.hicolor-icon-theme}/share''${XDG_DATA_DIRS:+:$XDG_DATA_DIRS}"
            '';
          };
        }
      );

      formatter = forDevSystems (system: nixpkgs.legacyPackages.${system}.nixfmt-tree);
      overlays.default = final: _prev: { incipit = mkPackage final; };
    };
}
