.PHONY: test dashboard fetch-private fetch-voidstrap stage iso container clean

test: ## run dashboard unit and integration tests
	cd dashboard && GOMAXPROCS=6 go test ./...

dashboard: ## build the dashboard binary into the image tree
	scripts/build-dashboard.sh

fetch-private: ## stage patched Xvnc and optional Revolution Macro bundle
	scripts/fetch-rerdp-vnc.sh

fetch-voidstrap: ## stage the Voidstrap 2.0.0.0 package
	scripts/fetch-voidstrap.sh

stage: dashboard fetch-private fetch-voidstrap ## build binary and stage build inputs

iso: ## build the hybrid ISO in Docker (Debian 13)
	scripts/build-iso.sh

container: ## run the systemd integration test container
	scripts/test-container.sh

clean:
	sudo rm -rf image/chroot image/cache image/*.iso image/build.log \
	       image/config/binary image/config/bootstrap image/config/chroot \
	       image/config/common image/config/source
