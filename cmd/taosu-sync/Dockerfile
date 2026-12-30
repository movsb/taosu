FROM scratch
COPY taosu-sync /taosu-sync
USER 65532:65532
WORKDIR /data
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/taosu-sync","-data","/data","-listen",":8080"]
CMD ["serve"]
