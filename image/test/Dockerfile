# Integration-test image: boots the appliance services under systemd inside a
# container (software rendering only) to validate the session + dashboard glue.
# Not part of the shipped OS.
FROM debian:13

ENV DEBIAN_FRONTEND=noninteractive

RUN sed -i 's/Components: main/Components: main contrib non-free non-free-firmware/' /etc/apt/sources.list.d/debian.sources \
 && apt-get update -qq \
 && apt-get install -y -qq --no-install-recommends \
      systemd systemd-sysv dbus dbus-user-session libpam-systemd procps \
      iproute2 iputils-ping curl sudo xauth vim-tiny \
 && rm -rf /var/lib/apt/lists/*

COPY package-lists/forgeos.list.chroot /tmp/pkg.txt
RUN apt-get update -qq \
 && apt-get install -y -qq --no-install-recommends $(grep -v '^#' /tmp/pkg.txt | grep -v '^[[:space:]]*$' | tr '\n' ' ') \
 && rm -rf /var/lib/apt/lists/*

# Appliance files (services, scripts, config, dashboard binary, noVNC).
COPY includes.chroot/ /

# Create the appliance user and pull in /etc/skel autostart + Plasma configs.
RUN useradd -m -u 1000 -s /bin/bash macro \
 && echo 'macro:macro' | chpasswd \
 && usermod -aG video,render,sudo macro

# Enable the appliance services (no running systemd needed for symlinks).
RUN mkdir -p /etc/systemd/system/multi-user.target.wants \
 && ln -sf /etc/systemd/system/macro-setup.service /etc/systemd/system/multi-user.target.wants/macro-setup.service \
 && ln -sf /etc/systemd/system/macro-provision.service /etc/systemd/system/multi-user.target.wants/macro-provision.service \
 && ln -sf /etc/systemd/system/macro-dashboard.service /etc/systemd/system/multi-user.target.wants/macro-dashboard.service \
 && ln -sf /etc/systemd/system/macro-session.service /etc/systemd/system/multi-user.target.wants/macro-session.service

CMD ["/sbin/init"]
